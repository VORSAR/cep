"""Which names a statement reads from its module: a name a function, lambda or comprehension binds is that scope's own,
by Python's scoping rules, and a read of it is no read of a module-level name of the same spelling. A read that comes
before every binding of the name in its scope counts as the module's: in a function it fails as it runs, and in a class
body it is the module's."""

import ast
from collections.abc import Iterator

FUNCTIONS = (ast.FunctionDef, ast.AsyncFunctionDef)
Position = tuple[int, int]


def _position(node: ast.AST) -> Position:
    return node.lineno, node.col_offset


def _own_bindings(body: list[ast.stmt]) -> Iterator[tuple[str, Position]]:
    """(name, where) for each binding the statements make in their own scope, whatever block holds it; a nested def's
    or class's name is one, what its body binds is not."""
    stack: list[ast.AST] = list(body)
    while stack:
        node = stack.pop()
        match node:
            case ast.FunctionDef(name=name) | ast.AsyncFunctionDef(name=name) | ast.ClassDef(name=name):
                yield name, _position(node)
                continue
            case ast.Lambda():
                continue
            case ast.ListComp() | ast.SetComp() | ast.DictComp() | ast.GeneratorExp():
                walruses = (n for n in ast.walk(node) if isinstance(n, ast.NamedExpr))
                yield from ((w.target.id, _position(w)) for w in walruses)
                continue
            case ast.Name(id=name, ctx=ast.Store()):
                yield name, _position(node)
            case ast.Import(names=aliases) | ast.ImportFrom(names=aliases):
                yield from ((a.asname or a.name.partition(".")[0], _position(node)) for a in aliases)
            case ast.ExceptHandler(name=str(name)) | ast.MatchAs(name=str(name)) | ast.MatchStar(name=str(name)):
                yield name, _position(node)
            case ast.MatchMapping(rest=str(name)):
                yield name, _position(node)
        stack += ast.iter_child_nodes(node)


BLOCKS = (ast.If, ast.For, ast.While, ast.With, ast.Try, ast.TryStar, ast.Match)


def class_reads(cls: ast.ClassDef) -> Iterator[tuple[ast.Name, bool]]:
    """Each name a class body reads before it has bound its own, and binds as well: Python takes the module's then, past
    every function around the class. A statement reads what it needs before it binds its names, so `ROWS = [*ROWS]`
    reads the module's ROWS. With it whether that is certain: what a block or a walrus binds may be there or not, and
    `ROWS += [1]` reads the module's name where it binds the class's."""
    named = {name for name, _ in _own_bindings(cls.body)}
    bound: set[str] = set()
    perhaps: set[str] = set()
    for statement in cls.body:
        names = {name for name, _ in _own_bindings([statement])}
        unsure = {n.target.id for n in ast.walk(statement) if isinstance(n, ast.NamedExpr)} & names
        if isinstance(statement, BLOCKS):
            unsure = names
        elif isinstance(statement, ast.AnnAssign) and statement.value is None:
            names = set()
        for read in _class_scope_reads(statement):
            if read.id in named - bound:
                yield read, isinstance(read.ctx, ast.Load) and read.id not in perhaps | unsure
        runs_here = ast.walk(statement) if isinstance(statement, (ast.Delete, *BLOCKS)) else ()
        gone = {n.id for n in runs_here if isinstance(n, ast.Name) and isinstance(n.ctx, ast.Del)}
        perhaps = (perhaps - gone if isinstance(statement, ast.Delete) else perhaps | bound & gone) | unsure
        bound = (bound - gone) | (names - unsure)


def _class_scope_reads(statement: ast.stmt) -> Iterator[ast.Name]:
    """The names a statement of a class body reads in the class's own scope as it runs: not what a def's, a lambda's or
    a nested class's body reads, nor a comprehension outside its first iterable, which do not see the class, nor an
    annotation, which is read once the class is made."""
    stack: list[ast.AST | None] = [statement]
    while stack:
        node = stack.pop()
        match node:
            case ast.Name(ctx=ast.Load()) | ast.AugAssign(target=ast.Name()):
                if isinstance(node, ast.Name):
                    yield node
                else:
                    yield node.target
                    stack.append(node.value)
            case ast.FunctionDef() | ast.AsyncFunctionDef():
                stack += [*node.decorator_list, *node.args.defaults, *node.args.kw_defaults]
            case ast.Lambda():
                stack += [*node.args.defaults, *node.args.kw_defaults]
            case ast.ClassDef():
                stack += [*node.decorator_list, *node.bases, *(keyword.value for keyword in node.keywords)]
            case ast.ListComp() | ast.SetComp() | ast.DictComp() | ast.GeneratorExp():
                stack.append(node.generators[0].iter)
            case ast.AnnAssign():
                stack += [node.target, node.value]
            case ast.TypeAlias() | None:
                pass
            case _:
                stack += ast.iter_child_nodes(node)


def evaluated(statement: ast.stmt) -> Iterator[ast.AST]:
    """The parts of a top-level statement that run as its module loads: a class's body does, and the body of a function
    or a lambda, and an annotation, do not."""
    stack: list[ast.AST | None] = [statement]
    while stack:
        node = stack.pop()
        if node is None:
            continue
        yield node
        match node:
            case ast.FunctionDef() | ast.AsyncFunctionDef():
                stack += [*node.decorator_list, *node.args.defaults, *node.args.kw_defaults]
            case ast.Lambda():
                stack += [*node.args.defaults, *node.args.kw_defaults]
            case ast.AnnAssign():
                stack += [node.target, node.value]
            case ast.TypeAlias():
                pass
            case _:
                stack += ast.iter_child_nodes(node)


def module_reads(statement: ast.stmt) -> frozenset[str]:
    """The names a top-level statement reads, or binds, in the module's own scope."""
    found: set[str] = set()
    _read(statement, [], found)
    return frozenset(found)


# A scope a name is looked up in, innermost last: (the names it binds -> where each is first bound, whether it is a
# class body, which no scope inside it sees).
Scopes = list[tuple[dict[str, Position], bool]]
FIRST: Position = (0, 0)  # a parameter's place, and a comprehension's target's: before every read of it


def _read(node: ast.AST, scopes: Scopes, found: set[str]) -> None:
    match node:
        case ast.Name(id=name):
            if not _is_own(name, _position(node), scopes):
                found.add(name)
            return
        case ast.FunctionDef() | ast.AsyncFunctionDef():
            _function(node, node.body, scopes, found)
            return
        case ast.Lambda():
            _function(node, [], scopes, found)
            return
        case ast.ClassDef():
            for part in (*node.decorator_list, *node.bases, *node.keywords, *node.type_params):
                _read(part, scopes, found)
            found |= {read.id for read, _ in class_reads(node)}
            # a statement of a block may not run, and a class body then reads the module's name
            direct = [s for s in node.body if isinstance(s, (ast.Assign, ast.AnnAssign, ast.Import, ast.ImportFrom))]
            bound = _first([*direct, *(s for s in node.body if isinstance(s, (*FUNCTIONS, ast.ClassDef)))])
            for s in node.body:
                _read(s, [*scopes, (bound, True)], found)
            return
        case ast.ListComp() | ast.SetComp() | ast.DictComp() | ast.GeneratorExp():
            _read(node.generators[0].iter, scopes, found)  # evaluated in the scope around the comprehension
            targets = {n.id: FIRST for g in node.generators for n in ast.walk(g.target) if isinstance(n, ast.Name)}
            inner = [*scopes, (targets, False)]
            for k, generator in enumerate(node.generators):
                parts = [generator.target, *generator.ifs, *([generator.iter] if k else [])]
                for part in parts:
                    _read(part, inner, found)
            values = [node.key, node.value] if isinstance(node, ast.DictComp) else [node.elt]
            for value in values:
                _read(value, inner, found)
            return
    for child in ast.iter_child_nodes(node):
        _read(child, scopes, found)


def _function(node: ast.AST, body: list[ast.stmt], scopes: Scopes, found: set[str]) -> None:
    arguments = node.args
    annotated = [a for a in ast.walk(arguments) if isinstance(a, ast.arg)]
    outside = [*arguments.defaults, *arguments.kw_defaults, *(a.annotation for a in annotated)]
    if not isinstance(node, ast.Lambda):
        outside += [*node.decorator_list, *node.type_params, node.returns]
    for part in outside:
        if part is not None:
            _read(part, scopes, found)
    bound = _first(body) | {a.arg: FIRST for a in annotated}
    for statement in body:
        for declared in (n for n in ast.walk(statement) if isinstance(n, ast.Global)):
            found |= set(declared.names)
            bound = {name: where for name, where in bound.items() if name not in declared.names}
    for part in body if not isinstance(node, ast.Lambda) else [node.body]:
        _read(part, [*scopes, (bound, False)], found)


def _first(body: list[ast.stmt]) -> dict[str, Position]:
    first: dict[str, Position] = {}
    for name, where in _own_bindings(body):
        first[name] = min(where, first.get(name, where))
    return first


def _is_own(name: str, where: Position, scopes: Scopes) -> bool:
    """Whether the innermost scope that binds a name has bound it before the read. A class body's names are seen only
    from the body itself."""
    for depth, (bound, is_class) in enumerate(reversed(scopes)):
        if name in bound and not (is_class and depth):
            if bound[name] <= where:
                return True
            if not is_class:
                return False
    return False
