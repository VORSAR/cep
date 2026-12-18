"""Whether an import brings a test to the module it stands in. unittest's loader runs every TestCase class a test
module holds, one it imported too, so an import that is added, dropped, or moved with a test may change which tests a
module runs, and no test's own text shows it. An import passes only when what it binds is known to hold no test: a
module, a function, a constant, or a class with no test method anywhere in its resolution order. What cannot be
resolved counts as a test."""

import ast
import builtins
import collections
import contextlib
import os.path
import re
import sysconfig
import unittest

from gate.bench import rename_map, rename_scopes


def module_bindings(tree: ast.Module, *, comprehensions: bool = True) -> list[str]:
    """Each binding of a name in a module's own scope, once per binding: what a statement outside every function and
    class body binds (a def's or class's name, an assignment's, an import's, a loop's, a with's, an except's, a
    pattern's), and each name a global statement anywhere declares. A comprehension's variables count too, which only
    makes the rules reading this stricter, unless comprehensions is false."""
    names = [name for node in ast.walk(tree) if isinstance(node, ast.Global) for name in node.names]
    stack: list[ast.AST] = [tree]
    while stack:
        node = stack.pop()
        for child in ast.iter_child_nodes(node):
            match child:
                case ast.FunctionDef() | ast.AsyncFunctionDef() | ast.ClassDef():
                    names.append(child.name)
                    # its decorators, defaults, annotations and bases run in the module's scope; its body does not
                    stack += [part for part in ast.iter_child_nodes(child) if not any(part is s for s in child.body)]
                case ast.Lambda():
                    stack.append(child.args)
                case ast.comprehension() if not comprehensions:
                    stack.append(ast.Tuple([child.iter, *child.ifs], ast.Load()))  # its target is its own
                case ast.Name(ctx=ast.Store() | ast.Del()):
                    names.append(child.id)
                case ast.alias():
                    names.append((child.asname or child.name).partition(".")[0])
                case ast.ExceptHandler(name=str()) | ast.MatchAs(name=str()) | ast.MatchStar(name=str()):
                    names.append(child.name)
                    stack.append(child)
                case ast.MatchMapping(rest=str()):
                    names.append(child.rest)
                    stack.append(child)
                case _:
                    stack.append(child)
    return names


def binding_counts(tree: ast.Module) -> collections.Counter[str]:
    """How often a module's own scope binds each name: a comprehension's variables are its own, and every `import a.b`
    of one package binds the one package."""
    packages = [
        alias.name.partition(".")[0]
        for statement in tree.body
        if isinstance(statement, ast.Import)
        for alias in statement.names
        if not alias.asname
    ]
    again = collections.Counter(packages) - collections.Counter(set(packages))
    return collections.Counter(module_bindings(tree, comprehensions=False)) - again


# The functions that give a plain value, never a class: these two whatever their arguments are, and those of os.path
# while a text's methods are str's own (Brings.texts_are_plain). Any other may hand on a class.
PLAIN_BUILTINS = ("len", "sorted")
PATH_FUNCTIONS = ("abspath", "basename", "dirname", "join", "normpath", "realpath", "relpath")
TEXT_NAMES = frozenset({*dir(str), *dir(bytes)}) - frozenset(dir(object))
DISPLAYS = (ast.Constant, ast.JoinedStr, ast.Tuple, ast.List, ast.Set, ast.Dict)
# Methods that give text or bytes on every standard value that has them.
TEXT_METHODS = ("decode", "encode", "format", "getvalue", "hexdigest", "join", "lower", "replace", "strip", "upper")
OPERATOR_METHOD = re.compile(
    r"__[ri]?(add|and|divmod|eq|floordiv|ge|gt|invert|le|lshift|lt|matmul|mod|mul|ne|neg|or|pos|pow|rshift|sub|truediv"
    r"|xor)__"
)
ORDERS = (ast.Lt, ast.LtE, ast.Gt, ast.GtE)
DECLARED = frozenset({"str", "bytes", "int", "float", "bool"})  # and None, whose annotation is a constant
UNKNOWN, INSTANCE, STANDARD = 0, 1, 2  # what a value is: see Brings._value_kind


def _bound_value(target: ast.expr, value: ast.expr, name: str) -> ast.expr | None:
    """The expression an assignment's target gives name: the value itself, or, when both sides are displays of one
    length with no starred item, the item at the name's place; None when the target does not bind name so."""
    match target, value:
        case ast.Name(id=found), _ if found == name:
            return value
        case ((ast.Tuple(elts=targets) | ast.List(elts=targets)), (ast.Tuple(elts=values) | ast.List(elts=values))):
            if len(targets) == len(values) and not any(isinstance(e, ast.Starred) for e in (*targets, *values)):
                pairs = zip(targets, values, strict=True)
                return next((v for t, item in pairs if (v := _bound_value(t, item, name)) is not None), None)
    return None


def _is_test_name(name: str) -> bool:
    """A name unittest's loader takes for a test method's on a TestCase class."""
    return name.startswith("test") or name == "runTest"


def _deleted(tree: ast.Module) -> set[str]:
    """The names a module deletes at its top level and does not bind again: unittest, which loads the module whole,
    never sees them."""
    gone: set[str] = set()
    for statement in tree.body:
        if isinstance(statement, ast.Delete):
            gone |= {target.id for target in statement.targets if isinstance(target, ast.Name)}
        else:
            gone -= set(module_bindings(ast.Module([statement], [])))
    return gone


class _Scope:
    """Where a value is judged: a module's top level, or a function's body inside it."""

    def __init__(
        self, module: str, body: list[ast.stmt], outer: _Scope | None = None, args: ast.arguments | None = None
    ) -> None:
        self.module, self.body, self.outer = module, body, outer
        self.bound = collections.Counter(module_bindings(ast.Module(body, [])))
        self.judged: dict[str, int] = {}
        for argument in (a for a in ast.walk(args) if isinstance(a, ast.arg)) if args is not None else ():
            self.bound[argument.arg] += 2  # whatever the call gives it


class Brings:
    """What the imports of one side's modules bring."""

    def __init__(self, index: dict[str, rename_scopes.PyModule]) -> None:
        self.index = index
        self.hierarchy = rename_scopes.Hierarchy(index)
        self._judged: dict[tuple[str, str], bool] = {}
        self._operators: bool | None = None  # whether a module binds an operator's method
        self._texts: bool | None = None  # what texts_are_plain gives
        self._returns: dict[tuple[str, str], int] = {}  # (module, function) -> what it gives
        self._bound: dict[str, collections.Counter[str]] = {}  # a module -> binding_counts

    def no_test(self, importer: str, node: ast.Import | ast.ImportFrom, alias: ast.alias) -> bool:
        """Whether an import's alias brings no test to the module importer."""
        if isinstance(node, ast.Import) and not alias.asname:
            return True  # the name of a top-level package, always a module
        if (alias.asname or alias.name) in _deleted(self.index[importer].tree):
            return True
        if isinstance(node, ast.Import):
            source, _, name = alias.name.rpartition(".")
            return self._is_module(source, name)
        return not node.level and self.name_brings_no_test(node.module or "", alias.name)

    def name_is_free(self, module: str, name: str) -> bool:
        """Whether an import of a module's top level that binds name may come or go without a test coming or going with
        it. unittest loads test modules alone, so a support module's import brings it nothing."""
        if not rename_map.is_test_module(module):
            return True
        return all(
            self.no_test(module, statement, alias)
            for statement in self.index[module].tree.body
            if isinstance(statement, (ast.Import, ast.ImportFrom))
            for alias in statement.names
            if (alias.asname or alias.name.partition(".")[0]) == name
        )

    def imported(self, module: str) -> list[str]:
        """The names the imports of a module's top level bind, in order."""
        imports = [s for s in self.index[module].tree.body if isinstance(s, (ast.Import, ast.ImportFrom))]
        return [alias.asname or alias.name.partition(".")[0] for s in imports for alias in s.names]

    def bringing(self, module: str) -> list[str]:
        """The imported names that may bring a module a test, in order."""
        return [name for name in self.imported(module) if not self.name_is_free(module, name)]

    def operators_give_values(self) -> bool:
        """Whether no module binds an operator's method, so that an operator gives what the standard types give."""
        if self._operators is None:
            bound = (
                node.name if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)) else node.id
                for module in self.index.values()
                for node in ast.walk(module.tree)
                if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef))
                or (isinstance(node, ast.Name) and isinstance(node.ctx, ast.Store))
            )
            self._operators = any(OPERATOR_METHOD.fullmatch(name) for name in bound)
        return not self._operators

    def texts_are_plain(self) -> bool:
        """Whether no class of the repository is a text with methods of its own: none that derives from str or bytes,
        or from what is not known, binds a name either has or an operator's method, itself or by a base."""
        if self._texts is None:
            self._texts = not any(
                self._is_own_text(name, node)
                for name, module in self.index.items()
                for node in ast.walk(module.tree)
                if isinstance(node, ast.ClassDef)
            )
        return self._texts

    def _is_own_text(self, module: str, node: ast.ClassDef) -> bool:
        family = [(module, node)]  # the class and each repository base, added as it is met
        names: set[str] = set()
        may_be_text = False
        for reader, cls in family:
            names |= set(module_bindings(ast.Module(cls.body, [])))
            for base in (b.value if isinstance(b, ast.Subscript) else b for b in cls.bases):
                own = self.hierarchy.base_class(reader, base)
                found = self.hierarchy.node(own) if own is not None else None
                if found is None:
                    outside = self.named_outside(reader, base)
                    is_known = outside is not None and isinstance(outside[0], type)
                    may_be_text |= not is_known or issubclass(outside[0], (str, bytes))
                elif all(found is not known for _, known in family):
                    family.append((own.module, found))
        return may_be_text and any(name in TEXT_NAMES or OPERATOR_METHOD.fullmatch(name) for name in names)

    def is_declared_value(self, module: str, statement: ast.stmt) -> bool:
        """Whether a statement gives one name the result of a call of one plain def of the repository that declares a
        str, bytes, int, float, bool or None. The declaration is trusted for what the def's text does not show, and not
        where the call reaches a class that holds a test: it may be what the def gives all the same."""
        match statement:
            case ast.Assign(targets=[ast.Name()], value=ast.Call(func=func)):
                pass
            case ast.AnnAssign(target=ast.Name(), value=ast.Call(func=func)):
                pass
            case _:
                return False
        root = func.value if isinstance(func, ast.Attribute) else func
        own = module_bindings(self.index[module].tree)
        if not isinstance(root, ast.Name) or own.count(root.id) != 1 or "*" in own:
            return False
        found = rename_scopes.references(self.index, module, self.hierarchy).get(func)
        if not isinstance(found, rename_scopes.Binding) or found.scope or found.module not in self.index:
            return False
        tree = self.index[found.module].tree
        bound = module_bindings(tree)
        defs = [s for s in tree.body if isinstance(s, ast.FunctionDef) and s.name == found.name]
        if len(defs) != 1 or bound.count(found.name) != 1 or "*" in bound:
            return False
        made = defs[0]
        if (
            made.decorator_list
            or made.type_params
            or any(isinstance(n, ast.Yield | ast.YieldFrom) for n in ast.walk(made))
        ):
            return False
        match made.returns:
            case ast.Constant(value=None):
                return not self._reaches_a_test(module, statement)
            case ast.Name(id=name) if name in DECLARED and name not in bound:
                return not self._reaches_a_test(module, statement)
        return False

    def _reaches_a_test(self, module: str, statement: ast.stmt) -> bool:
        """Whether a statement names a class that may hold a test, or what it names does: a function's body, a value
        or a class of any module, each read whole."""
        pending: list[tuple[str, ast.stmt]] = [(module, statement)]
        seen: set[tuple[str, str]] = set()
        while pending:
            reader, node = pending.pop()
            references = rename_scopes.references(self.index, reader, self.hierarchy)
            for inner in (n for n in ast.walk(node) if isinstance(n, (ast.Name, ast.Attribute))):
                for one in self.hierarchy.denoted(reader, inner, references.get(inner)):
                    if not isinstance(one, rename_scopes.Binding) or one.holder >= 0 or one.module not in self.index:
                        continue
                    if self.hierarchy.is_class(one) and not self._is_testless(one):
                        return True
                    key = (one.module, (*one.scope, one.name)[0])
                    if key not in seen:
                        seen.add(key)
                        body = self.index[one.module].tree.body
                        pending += [(one.module, s) for s in body if key[1] in module_bindings(ast.Module([s], []))]
        return False

    def name_brings_no_test(self, source: str, name: str) -> bool:
        """Whether `from source import name` binds no test: a name a module imported itself is followed to where it
        comes from."""
        key = (source, name)
        if key not in self._judged:
            self._judged[key] = False  # a name that is followed back to itself is never resolved
            self._judged[key] = self._name(source, name)
        return self._judged[key]

    def _is_module(self, source: str, name: str) -> bool:
        """A submodule is one only when its package leaves the name alone: an import reads the package's own attribute,
        or asks its __getattr__, before it takes the submodule."""
        return source not in self.index or not {name, "__getattr__", "*"} & set(
            module_bindings(self.index[source].tree)
        )

    def is_standard_test_class(self, node: ast.Import | ast.ImportFrom, alias: ast.alias) -> bool:
        """Whether an alias brings one of unittest's own test classes, or one a standard module derives from them."""
        found = self._outside(node.module or "", alias.name) if isinstance(node, ast.ImportFrom) else None
        return found is not None and isinstance(found[0], type) and issubclass(found[0], unittest.TestCase)

    def _name(self, source: str, name: str) -> bool:
        if f"{source}.{name}" in self.index:
            return self._is_module(source, name)
        if source not in self.index:
            found = self._outside(source, name)
            return found is not None and _has_no_test(found[0])
        tree = self.index[source].tree
        if self.hierarchy.is_class(cls := rename_scopes.Binding(source, (), name)):
            return module_bindings(tree).count(name) == 1 and self._is_testless(cls)
        bound = module_bindings(tree)
        for statement in tree.body if bound.count(name) == 1 and "*" not in bound else []:
            for alias in statement.names if isinstance(statement, (ast.Import, ast.ImportFrom)) else []:
                if (alias.asname or alias.name.partition(".")[0]) == name:
                    return self.no_test(source, statement, alias)
        return self._is_function_or_constant(source, name)

    def _is_testless(self, cls: rename_scopes.Binding) -> bool:
        """Whether a repository class holds no test: no name a test has in a class of its resolution order, each base
        known, and nothing that makes it another class than its text shows."""
        for owner in self.hierarchy.mro(cls):
            node = self.hierarchy.node(owner)
            if (
                node is None
                or node.keywords
                or not all(self._keeps_the_class(owner.module, d) for d in node.decorator_list)
            ):
                return False
            if any(self._may_bind_a_test(owner.module, statement) for statement in node.body):
                return False
            for base in node.bases:
                base = base.value if isinstance(base, ast.Subscript) else base
                if self.hierarchy.base_class(owner.module, base) is None:
                    found = self.named_outside(owner.module, base)
                    if found is None or not isinstance(found[0], type) or _holds_a_test(found[0]):
                        return False
        return True

    def _keeps_the_class(self, module: str, decorator: ast.expr) -> bool:
        """A dataclass decorator gives the class back."""
        func = decorator.func if isinstance(decorator, ast.Call) else decorator
        found = self.named_outside(module, func)
        return found is not None and getattr(found[0], "__qualname__", "") == "dataclass"

    def _may_bind_a_test(self, module: str, statement: ast.stmt) -> bool:
        """Whether a statement of a class body gives the class a test: a field that is only annotated gives it nothing,
        and a literal is no method."""
        if isinstance(statement, (ast.FunctionDef, ast.AsyncFunctionDef)):
            return _is_test_name(statement.name) or statement.name == "__init_subclass__"
        if isinstance(statement, ast.AnnAssign) and statement.value is None:
            return False
        names = [name for name in module_bindings(ast.Module([statement], [])) if _is_test_name(name)]
        value = statement.value if isinstance(statement, (ast.Assign, ast.AnnAssign)) else None
        return bool(names) and (value is None or not isinstance(value, DISPLAYS))

    def named_outside(self, module: str, node: ast.expr) -> tuple[object] | None:
        """The standard library's or a builtin's object an expression of a module names; None when it names none."""
        spelled = ast.unparse(node) if isinstance(node, (ast.Name, ast.Attribute)) else ""
        root, _, rest = spelled.partition(".")
        bound = self._counts(module)
        if not bound[root]:
            return (getattr(builtins, root),) if root and not rest and hasattr(builtins, root) else None
        for statement in self.index[module].tree.body if bound[root] == 1 else []:
            for alias in statement.names if isinstance(statement, (ast.Import, ast.ImportFrom)) else []:
                if (alias.asname or alias.name.partition(".")[0]) != root:
                    continue
                if isinstance(statement, ast.ImportFrom):
                    dotted = f"{statement.module}.{alias.name}"
                else:
                    dotted = alias.name if alias.asname else root
                source, _, name = f"{dotted}.{rest}".rstrip(".").rpartition(".")
                return self._outside(source, name) if source else self._outside(name, "")
        return None

    def _counts(self, module: str) -> collections.Counter[str]:
        if module not in self._bound:
            self._bound[module] = binding_counts(self.index[module].tree)
        return self._bound[module]

    def _outside(self, source: str, name: str) -> tuple[object] | None:
        """The object a from-import of name from source, a module outside the repository, binds, looked up in the pinned
        interpreter's standard library: the module's attribute before its submodule, as the import does; source itself
        when there is no name. A module whose import runs code is never imported: only a constant read from its source
        (_source_constant). None for a name of any other module, or one the lookup does not find, and for __future__:
        its import changes how the whole module compiles."""
        if source == "__future__" or rename_scopes.is_repo_module(self.index, source.partition(".")[0]):
            return None
        if source in rename_scopes.STDLIB_RUNNING_ON_IMPORT:
            return _source_constant(source, name)
        for module, attribute in ((source, name), (f"{source}.{name}", "")):
            if not rename_scopes.importable_stdlib(module):
                return None
            try:
                found: object = rename_scopes.import_isolated(module)
                return (getattr(found, attribute) if attribute else found,)
            except ImportError, AttributeError, Warning:
                continue
        return None

    def _is_function_or_constant(self, module: str, name: str) -> bool:
        """Whether a module binds name once, at its top level, to a function or a value that is no class, never to what
        may be a class. A function is a def that no decorator may replace. Everything _value_kind does not know may be a
        class. So is every name of a module that imports *, which may bind any of them again."""
        tree = self.index[module].tree
        scope = _Scope(module, tree.body)
        if "*" in scope.bound or scope.bound[name] != 1:
            return False
        defs = [s for s in tree.body if isinstance(s, (ast.FunctionDef, ast.AsyncFunctionDef)) and s.name == name]
        functions = [d for d in defs if all(self._keeps_a_function(module, part) for part in d.decorator_list)]
        return bool(functions) or self._name_kind(scope, name) != UNKNOWN

    def _keeps_a_function(self, module: str, decorator: ast.expr) -> bool:
        """The decorator of a context manager gives a function that makes one."""
        found = self.named_outside(module, decorator)
        return found is not None and found[0] is contextlib.contextmanager

    def _name_kind(self, scope: _Scope, name: str) -> int:
        """What the one value a scope binds name to is; a name being judged is unknown: one read in its own value."""
        if name not in scope.bound and scope.outer is not None:
            return self._name_kind(scope.outer, name)
        if name not in scope.judged:
            scope.judged[name] = UNKNOWN
            values = [
                value
                for statement in (s for top in scope.body for s in ast.walk(top))
                if isinstance(statement, (ast.Assign, ast.AnnAssign)) and statement.value is not None
                for target in (statement.targets if isinstance(statement, ast.Assign) else [statement.target])
                if (value := _bound_value(target, statement.value, name)) is not None
            ]
            if scope.bound[name] == 1 and len(values) == 1:
                scope.judged[name] = self._value_kind(scope, values[0])
        return scope.judged[name]

    def _operand_kind(self, scope: _Scope, value: ast.expr) -> int:
        return self._name_kind(scope, value.id) if isinstance(value, ast.Name) else self._value_kind(scope, value)

    def _value_kind(self, scope: _Scope, value: ast.expr) -> int:
        """STANDARD for a value of the standard library's types: a literal, an f-string, a container display or
        comprehension, a call that makes one, an operator or comparison on such values. INSTANCE for an instance of a
        repository class, whose operators may give anything, and so may the order of two containers of them: it is
        what their items' operator gives. UNKNOWN for everything else: another call's result, a name, an attribute, a
        subscript, a boolean operator."""
        match value:
            case ast.Constant() | ast.JoinedStr() | ast.Tuple() | ast.List() | ast.Set() | ast.Dict():
                return STANDARD
            case ast.ListComp() | ast.SetComp() | ast.DictComp() | ast.GeneratorExp():
                return STANDARD
            case ast.Call(func=func):
                return self._call_kind(scope, func)
            case ast.BinOp(left=left, right=right):
                parts = [left, right]
            case ast.UnaryOp(operand=only):
                parts = [only]
            case ast.Compare(left=left, ops=operators, comparators=others):
                if any(isinstance(o, ORDERS) for o in operators) and not self.operators_give_values():
                    return UNKNOWN
                parts = [left, *others]
            case _:
                return UNKNOWN
        return STANDARD if all(self._operand_kind(scope, part) == STANDARD for part in parts) else UNKNOWN

    def _call_kind(self, scope: _Scope, func: ast.expr) -> int:
        """What a call gives: an instance, when it is of a repository class whose text shows how it is made, or of a
        standard class that is no metaclass; text, of a method of a plain value; what a repository function returns; a
        plain value, when it is of a function listed above."""
        is_text = isinstance(func, ast.Attribute) and func.attr in TEXT_METHODS
        if is_text and self._operand_kind(scope, func.value) == STANDARD:
            return STANDARD
        root = next((n.id for n in ast.walk(func) if isinstance(n, ast.Name)), "")
        if scope.outer is not None and root in scope.bound:
            return UNKNOWN  # a function's own name: nothing below knows it
        cls = self.hierarchy.base_class(scope.module, func)
        if cls is not None:
            return INSTANCE if all(map(self.makes_instances, self.hierarchy.mro(cls))) else UNKNOWN
        found = self.named_outside(scope.module, func)
        if found is None:
            return self._returned(scope.module, func)
        if isinstance(found[0], type):
            return UNKNOWN if issubclass(found[0], type) else STANDARD
        of_texts = map(_path_function, PATH_FUNCTIONS) if self.texts_are_plain() else ()
        known = (*(getattr(builtins, name) for name in PLAIN_BUILTINS), re.compile, *of_texts)
        return STANDARD if any(found[0] is one for one in known) else UNKNOWN

    def _returned(self, module: str, func: ast.expr) -> int:
        """What a repository function gives, the least known of what it returns; UNKNOWN for a decorated one, one bound
        twice, and one that calls itself."""
        reference = self.hierarchy.names(module).get(func)
        if not isinstance(reference, rename_scopes.Binding) or reference.scope or reference.holder >= 0:
            return UNKNOWN
        module, name = reference.module, reference.name
        if (module, name) not in self._returns:
            self._returns[module, name] = UNKNOWN
            body = self.index[module].tree.body if module in self.index else []
            defs = [s for s in body if isinstance(s, ast.FunctionDef) and s.name == name]
            outer = _Scope(module, body)
            if len(defs) == 1 and outer.bound[name] == 1 and "*" not in outer.bound and not defs[0].decorator_list:
                self._returns[module, name] = self._least_returned(_Scope(module, defs[0].body, outer, defs[0].args))
        return self._returns[module, name]

    def _least_returned(self, scope: _Scope) -> int:
        own: list[ast.AST] = list(scope.body)
        kinds = [STANDARD]  # None, where the function ends without a return
        while own:
            node = own.pop()
            if isinstance(node, (ast.Yield, ast.YieldFrom)):
                return STANDARD  # a generator
            if isinstance(node, ast.Return) and node.value is not None:
                kinds.append(self._operand_kind(scope, node.value))
            if not isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef, ast.Lambda)):
                own += ast.iter_child_nodes(node)
        return min(kinds)

    def makes_instances(self, owner: rename_scopes.Binding) -> bool:
        """Whether a class leaves the making of an instance to Python: no __new__, no metaclass, no decorator that may
        give another object back, and each base from outside the repository a standard class."""
        node = self.hierarchy.node(owner)
        if (
            node is None
            or node.keywords
            or not all(self._keeps_the_class(owner.module, d) for d in node.decorator_list)
        ):
            return False
        if any(isinstance(s, (ast.FunctionDef, ast.AsyncFunctionDef)) and s.name == "__new__" for s in node.body):
            return False
        outside = [b for b in node.bases if self.hierarchy.base_class(owner.module, b) is None]
        found = [self.named_outside(owner.module, b) for b in outside]
        return all(f is not None and isinstance(f[0], type) and not issubclass(f[0], type) for f in found)


def _source_constant(module: str, name: str) -> tuple[object] | None:
    """The value a standard module that runs code as it loads (rename_scopes.STDLIB_RUNNING_ON_IMPORT) gives name, read
    from the pinned interpreter's source of it and never imported: a constant its top level binds name to once, by a
    plain assignment, and never deletes. None for every other name, and for a package, whose source is not read."""
    path = os.path.join(sysconfig.get_path("stdlib"), f"{module}.py")
    if not name or not os.path.isfile(path):
        return None
    with open(path, encoding="utf-8") as f:
        tree = ast.parse(f.read(), path)
    if module_bindings(tree).count(name) != 1 or "*" in module_bindings(tree):
        return None
    for statement in tree.body:
        if isinstance(statement, ast.Assign) and len(statement.targets) == 1:
            value = _bound_value(statement.targets[0], statement.value, name)
            if isinstance(value, ast.Constant):
                return (value.value,)
    return None


def _path_function(name: str) -> object:
    return getattr(os.path, name)


def _holds_a_test(cls: type) -> bool:
    return any(_is_test_name(name) and callable(getattr(cls, name, None)) for name in dir(cls))


def _has_no_test(found: object) -> bool:
    """Whether a standard library object, imported by name, gives a module no test. The loader leaves unittest's own
    two bases out by identity."""
    return (
        not isinstance(found, type)
        or found in (unittest.TestCase, unittest.FunctionTestCase)
        or not _holds_a_test(found)
    )
