"""The reach rule's clauses 1d, 4 and 5: loading a test module only binds names, to values made without an effect
(gate/runner/testreach.py). Effects follows the repository's functions and classes from their source; what it does not
know is an effect."""

import ast
import builtins
import copy
from collections import defaultdict
from collections.abc import Iterable, Iterator, Mapping, Sequence

from gate.runner.testreach_files import (
    COMPREHENSIONS,
    DEFINITIONS,
    FUNCTIONS,
    MUTATORS,
    File,
    Finding,
    Scope,
    Tree,
    argument_of,
    bindings,
    chain_of,
    evaluated_outside,
    is_dunder,
    is_main_block,
    root_of,
    within,
    words,
)
from gate.runner.testreach_reads import Reach

# Read by unittest, or by Python itself (any `__x__`), on the module.
HARNESS = frozenset({"setUpModule", "tearDownModule", "load_tests"})
# Registered for the whole module from inside a test.
MODULE_CLEANUPS = frozenset({"addModuleCleanup", "doModuleCleanups", "enterModuleContext"})


def _is_text(node: ast.expr) -> bool:
    return isinstance(node, ast.Constant) and isinstance(node.value, str)


def _only_binds(s: ast.stmt) -> bool:
    """Whether a statement at module or class level does nothing but bind names, its values apart (clause 5's)."""
    match s:
        case (
            ast.Import() | ast.ImportFrom() | ast.FunctionDef() | ast.AsyncFunctionDef() | ast.Pass() | ast.TypeAlias()
        ):
            return True
        case ast.Expr(value=ast.Constant()):
            return True
        case ast.Delete(targets=targets):
            return all(isinstance(t, ast.Name) for t in targets)
        case ast.Assign(targets=targets):
            return all(_is_name(t) for t in targets)
        case ast.AnnAssign(target=target) | ast.AugAssign(target=target):
            return isinstance(target, ast.Name)
    return False


def _is_name(target: ast.expr) -> bool:
    if isinstance(target, (ast.Tuple, ast.List)):
        return all(_is_name(t) for t in target.elts)
    return isinstance(target, ast.Name) or (isinstance(target, ast.Starred) and _is_name(target.value))


# Clause 5's lists. A call is effect-free when it makes a value of these, is a method below of a value made so, or is
# a repository function or class whose own body does no more.
BUILTINS = words(
    "abs all any ascii bin bool bytearray bytes chr classmethod complex dict dir divmod enumerate filter float "
    "format frozenset getattr hasattr hash hex int isinstance issubclass iter len list map max min next object "
    "oct ord pow property range repr reversed round set slice sorted staticmethod str sum super tuple type vars "
    "zip"
) | {n for n, v in vars(builtins).items() if isinstance(v, type) and issubclass(v, BaseException)}
# Standard modules whose every function only makes a value, and single functions and classes of others. Each gives what
# its arguments alone decide, the environment's content, or what the machine is (os.cpu_count, platform.system), the
# same for every module that asks; and changes nothing. The clock (CLOCKS below) passes too. Left out, and so refused:
# what changes its argument (struct.pack_into, base64.encode) or the process (decimal.setcontext), what reads the file
# system (READS_FILES below), and what draws at random (uuid.uuid4, random.random) or changes as it is drawn from
# (random.Random), which the module's tests would share.
PURE_MODULES = words(
    "binascii collections dataclasses datetime fractions ipaddress itertools math os.path re textwrap urllib.parse"
)
PURE = words(
    "ast.literal_eval ast.parse base64.b64decode base64.b64encode calendar.timegm contextlib.contextmanager "
    "copy.copy copy.deepcopy decimal.Decimal enum.auto functools.cache functools.lru_cache functools.partial "
    "hashlib.md5 hashlib.sha1 hashlib.sha256 hashlib.sha384 hashlib.sha512 html.escape html.unescape io.BytesIO "
    "io.StringIO json.dumps json.loads operator.itemgetter os.cpu_count os.environ.get pathlib.Path pathlib.PurePath "
    "pathlib.PurePosixPath platform.system shlex.join shlex.quote shlex.split string.Template struct.Struct "
    "struct.calcsize struct.pack struct.unpack tomllib.loads types.SimpleNamespace unicodedata.category "
    "unicodedata.normalize unittest.expectedFailure unittest.mock.patch unittest.mock.patch.dict "
    "unittest.mock.patch.multiple unittest.mock.patch.object unittest.skip unittest.skipIf unittest.skipUnless "
    "uuid.UUID zlib.compress zlib.crc32 zlib.decompress"
)
# The clock, in each of its spellings: one rule for all. A read of it changes nothing another test sees, and no test can
# change it before the modules load, so a test module may read it as it loads. time.sleep waits, and reads nothing.
CLOCKS = words(
    "datetime.date.today datetime.datetime.now datetime.datetime.today datetime.datetime.utcnow time.asctime "
    "time.clock_gettime time.clock_gettime_ns time.ctime time.gmtime time.localtime time.monotonic time.monotonic_ns "
    "time.perf_counter time.perf_counter_ns time.process_time time.process_time_ns time.strftime time.thread_time "
    "time.thread_time_ns time.time time.time_ns timeit.default_timer"
)
# Callables that keep the function they are given and do not call it.
KEEPS = frozenset(
    {"classmethod", "functools.cache", "functools.lru_cache", "functools.partial", "property", "staticmethod"}
)
# Methods with no effect on any standard value that has them but a path. `replace` renames a file when it has one
# argument (a Path's), so it needs two, or a value known to be text; a name also in FILE_METHODS below reads the file
# system on a path, so it has no effect only on a value, or through a class, known to be no path.
METHODS = words(
    "absolute as_posix astimezone bit_count casefold center combine copy count date decode difference digest "
    "encode endswith exists expandtabs expanduser find findall finditer format format_map from_bytes fromhex "
    "fromisoformat fromkeys fromtimestamp fullmatch get getvalue glob group groupdict groups hex hexdigest index "
    "intersection is_absolute is_dir is_file isalnum isalpha isascii isdecimal isdigit isdisjoint isidentifier "
    "islower isnumeric isoformat isprintable isspace issubset issuperset istitle isupper items iterdir join "
    "joinpath keys ljust lower lstrip maketrans match most_common now parse partition read_bytes read_text "
    "relative_to removeprefix removesuffix resolve rfind rglob rindex rjust rpartition rsplit rstrip search span "
    "split splitlines startswith strftime strip strptime sub swapcase symmetric_difference time timestamp "
    "timetuple title to_bytes today total_seconds translate union upper utctimetuple values weekday with_name "
    "with_stem with_suffix zfill"
)
# Methods that change their object: allowed on a value the same function made.
ON_OWN = MUTATORS | frozenset({"close", "read", "readline", "readlines", "seek", "write", "writelines", "writestr"})
OPENS = frozenset({"r", "rb", "rt", "tr", "br"})
# What reads the file system: what files there are, and what they hold, may change with what runs before a module loads
# (a product module's import, another process), so a test module may not read it as it loads. os.path's others, and a
# path's own methods (`parent`, `with_suffix`, `absolute`), only make a path.
READS_FILES = words(
    "filecmp.cmp filecmp.dircmp glob.glob glob.iglob json.load linecache.getline os.access os.listdir os.lstat "
    "os.path.exists os.path.getatime os.path.getctime os.path.getmtime os.path.getsize os.path.isdir os.path.isfile "
    "os.path.isjunction os.path.islink os.path.ismount os.path.lexists os.path.realpath os.path.samefile os.readlink "
    "os.scandir os.stat os.walk shutil.which tomllib.load"
)
FILE_METHODS = words(  # of a path: Path.resolve reads each link on the way
    "exists glob group is_dir is_file is_symlink iterdir lstat owner read_bytes read_text readlink resolve rglob "
    "samefile stat"
)
READ_FILES = "reads the file system; read it in a test, setUp or setUpClass, or a function a test calls"
# Standard modules none of whose classes is a path, so a path's method name on one reads no file: a regular expression's
# match has a `group`.
NO_PATHS = words("re")
# What makes a regular expression's match, whose `group` is no path's.
MATCHES = frozenset({"re.match", "re.search", "re.fullmatch"})
PATTERN_MATCHES = frozenset({"match", "search", "fullmatch"})
ARCHIVE = "zipfile.ZipFile"
MAKERS = frozenset({"copy.deepcopy", "io.BytesIO", "io.StringIO", "json.loads", "tomllib.load", "tomllib.loads"})
# Standard base classes whose instances are made without an effect.
BASES = words(
    "abc.ABC argparse ast.NodeTransformer ast.NodeVisitor collections contextlib.AbstractContextManager enum "
    "html.parser.HTMLParser importlib.abc json.JSONDecoder json.JSONEncoder string.Formatter typing unittest"
)
EXPLICIT = frozenset({"__call__", "__enter__", "__exit__", "__aenter__", "__aexit__"})  # run only where they are named
CLASS_HOOKS = frozenset({"__init_subclass__", "__set_name__"})
DEEP, OWN, NOT_OWN = 2, 1, 0  # made here to any depth; made here, holding other objects; made elsewhere
# How many values one walk looks at, and how deep it goes, before it gives up: names given each other have more ways
# through them than can be walked.
WALK_STEPS, WALK_DEPTH = 10_000, 100


def _pure(name: str) -> bool:
    """A standard callable with no effect: a clock, one listed, one of a listed module, or a method above of a class
    listed or of a listed module."""
    if name in PURE or name in CLOCKS:
        return True
    module = within(name, PURE_MODULES)
    rest = name[len(module) + 1 :] if module else name[len(within(name, PURE)) + 1 :]
    return bool(module and rest and "." not in rest) or (
        bool(module or within(name, PURE)) and name.rpartition(".")[2] in METHODS
    )


def _path_method(name: str) -> bool:
    """A path's method that reads the file system, named through a standard class or module rather than called on a
    path: `pathlib.Path.read_text(p)` reads what `p.read_text()` reads. Any class may be a path but one of a module
    known to have none."""
    receiver, _, method = name.rpartition(".")
    return method in FILE_METHODS and bool(within(receiver, PURE | PURE_MODULES)) and not within(receiver, NO_PATHS)


# The length of an expression's text a message shows whole.
SHOWN = 40


def _shown(node: ast.expr) -> str:
    """An expression's text for a message: whole when it is short; else with each call's arguments elided, so no name in
    it is cut."""
    text = ast.unparse(node)
    if len(text) <= SHOWN:
        return text
    short = copy.deepcopy(node)  # the node is the file's own tree, which other checks read
    for n in ast.walk(short):
        if isinstance(n, ast.Call) and (n.args or n.keywords):
            n.args, n.keywords = [ast.Constant(value=...)], []
    return ast.unparse(short)


# Where a standard callable takes a function it calls: the position by its name, and the keywords of any.
CALLED_AT = {
    "collections.defaultdict": 0,
    "filter": 0,
    "itertools.accumulate": 1,
    "itertools.dropwhile": 0,
    "itertools.filterfalse": 0,
    "itertools.groupby": 1,
    "itertools.starmap": 0,
    "itertools.takewhile": 0,
    "iter": 0,
    "map": 0,
    "re.sub": 1,
    "re.subn": 1,
    "sub": 0,
}
CALLED_AS = words(
    "cls default default_factory func key object_hook object_pairs_hook parse_constant parse_float parse_int repl"
)


class Effects:
    """Clause 5: whether evaluating an expression as a module loads does anything but make a value. It follows the
    repository's functions and classes from their source; whatever it does not know is an effect."""

    def __init__(self, tree: Tree, reaches: Mapping[str, Reach]) -> None:
        self.tree, self.reaches = tree, reaches
        self.done: dict[tuple[str, int], str] = {}
        self.steps = self.depth = 0  # of the walk `own` is in
        self.methods: dict[str, list[tuple[File, ast.AST]]] = defaultdict(list)  # a name -> each class's method
        self.properties: dict[str, list[tuple[File, ast.AST]]] = defaultdict(list)
        for file in tree.files.values():
            for node in file.nodes:
                if isinstance(node, FUNCTIONS) and isinstance(file.parent.get(node), ast.ClassDef):
                    self.methods[node.name].append((file, node))
                    if any(
                        chain_of(d).rpartition(".")[2] in ("property", "cached_property") for d in node.decorator_list
                    ):
                        self.properties[node.name].append((file, node))

    def module(self, file: File) -> Iterator[Finding]:
        yield from self._body(file, file.tree.body)

    def _body(self, file: File, body: Sequence[ast.stmt]) -> Iterator[Finding]:
        scope = Scope(file)
        for s in body:
            match s:
                case ast.Assign(targets=[target, *_], value=value):
                    yield from self._judged(scope, s, ast.unparse(target), [value])
                case ast.AnnAssign(target=target, annotation=annotation, value=value):
                    values = [annotation] if value is None else [annotation, value]
                    yield from self._judged(scope, s, ast.unparse(target), values)
                case ast.AugAssign(target=target, value=value):
                    yield from self._judged(scope, s, ast.unparse(target), [value])
                    if self.own(scope, target) == NOT_OWN:
                        yield self._finding(scope, s, ast.unparse(target), "changes a value made elsewhere")
                case ast.FunctionDef() | ast.AsyncFunctionDef():
                    yield from self._definition(scope, s)
                case ast.ClassDef():
                    yield from self._definition(scope, s)
                    yield from self._body(file, s.body)

    def _definition(self, scope: Scope, node: ast.AST) -> Iterator[Finding]:
        plain = [e for e in evaluated_outside(node) if e not in node.decorator_list]
        if isinstance(node, FUNCTIONS):  # evaluated by the floor Python, which runs the gate's entry points
            plain += [a.annotation for a in ast.walk(node.args) if isinstance(a, ast.arg) and a.annotation is not None]
            plain += [node.returns] if node.returns is not None else []
        yield from self._judged(scope, node, node.name, plain)
        for decorator in node.decorator_list:
            why = self.decorator(scope, decorator)
            if why:
                yield self._finding(scope, decorator, node.name, why)
        if isinstance(node, ast.ClassDef) and (why := self.subclassing(scope, node)):
            yield self._finding(scope, node, node.name, why)
        if node.name in CLASS_HOOKS:
            yield self._finding(scope, node, node.name, "runs as a class that uses it is made")

    def _judged(self, scope: Scope, node: ast.AST, name: str, values: Iterable[ast.expr]) -> Iterator[Finding]:
        for value in values:
            if why := self.effect(scope, value):
                yield self._finding(scope, node, name, why)

    def _finding(self, scope: Scope, node: ast.AST, name: str, why: str) -> Finding:
        text = f"{name}'s value has an effect as the module loads: {why}"
        return Finding(scope.file.path, node.lineno, "5", text)

    def decorator(self, scope: Scope, node: ast.expr) -> str:
        """A bare `@reg` is the call `reg(f)`, and `@reg(x)` the call `reg(x)`; a property's `@x.setter` is neither."""
        if isinstance(node, ast.Call):
            return self.effect(scope, node)
        if isinstance(node, ast.Attribute) and node.attr in ("setter", "deleter", "getter"):
            return ""
        return self.call(scope, ast.Call(func=node, args=[], keywords=[]))

    def subclassing(self, scope: Scope, node: ast.ClassDef) -> str:
        """Why making the class runs code: a metaclass, or a hook of a base class of the repository."""
        if any(k.arg == "metaclass" or k.arg is None for k in node.keywords):
            return "a metaclass"
        for file, base in self.bases(scope.file, node):
            if base is None:
                return "a base class the check cannot read"
            if any(isinstance(s, FUNCTIONS) and s.name == "__init_subclass__" for s in base.body):
                return f"__init_subclass__ of {file.module}.{base.name}"
            if why := self.subclassing(Scope(file), base):
                return why
        return ""

    def bases(self, file: File, node: ast.ClassDef) -> Iterator[tuple[File, ast.ClassDef | None]]:
        """Each repository base class; None for one that resolves to nothing. A standard one is left out."""
        for base in node.bases:
            base = base.value if isinstance(base, ast.Subscript) else base
            dotted = self.named(Scope(file), base)
            if not dotted:
                if not (isinstance(base, ast.Name) and base.id in BUILTINS) and not isinstance(base, ast.Call):
                    yield file, None
                continue
            for name in sorted(dotted):
                found = self.definition(name)
                if found is not None and isinstance(found[1], ast.ClassDef):
                    yield found[0], found[1]
                elif name.partition(".")[0] == "gate":
                    yield file, None

    def named(self, scope: Scope, node: ast.expr) -> set[str]:
        """The canonical names an expression stands for in a scope: the file's imports and its own definitions."""
        root = root_of(node)
        if root is None or scope.binds(root.id):
            return set()
        if root.id in scope.file.names:
            return self.reaches[scope.file.module].stands_for(node)
        chain = chain_of(node)
        if root.id in scope.file.top and chain:
            return self.tree.canonical(f"{scope.file.module}.{chain}")
        return set()

    def definition(self, dotted: str) -> tuple[File, ast.AST] | None:
        """The function, class or method of the repository a canonical name is."""
        file, rest = self.tree.module_of(dotted)
        if file is None or not rest or len(file.values.get(rest[0], [])) != 1:
            return None  # bound twice, it may be either
        node = file.defs.get(rest[0])
        for name in rest[1:]:
            members = node.body if isinstance(node, ast.ClassDef) else []
            named = [s for s in members if isinstance(s, DEFINITIONS) and s.name == name]
            node = named[0] if len(named) == 1 else None
        return (file, node) if node is not None else None

    def effect(self, scope: Scope, node: ast.AST) -> str:
        """Why evaluating `node` has an effect; "" when it has none. A lambda's body runs only when it is called."""
        stack: list[ast.AST] = [node]
        while stack:
            n = stack.pop()
            if isinstance(n, ast.Lambda) and scope.function is None:
                stack += evaluated_outside(n)
                continue
            if isinstance(n, ast.Call) and (why := self.call(scope, n)):
                return why
            if isinstance(n, ast.Attribute) and isinstance(n.ctx, ast.Load) and (why := self._property(scope, n)):
                return why
            stack += ast.iter_child_nodes(n)
        return ""

    def _property(self, scope: Scope, node: ast.Attribute) -> str:
        """A property of that name in any class of the repository may be the one read, unless the base is a module."""
        bases = self.named(scope, node.value)
        if node.attr not in self.properties or (bases and all(self._has_no_properties(b) for b in bases)):
            return ""
        return next((why for f, m in self.properties[node.attr] if (why := self.follow(f, m))), "")

    def _has_no_properties(self, dotted: str) -> bool:
        """A module, a class itself or a standard object: none runs a repository property."""
        file, rest = self.tree.module_of(dotted)
        return file is None or not rest or self.definition(dotted) is not None

    def call(self, scope: Scope, call: ast.Call) -> str:
        func = call.func
        dotted = self.named(scope, func)
        if dotted:
            return next((why for name in sorted(dotted) if (why := self._named_call(scope, call, name))), "")
        if isinstance(func, ast.Name):
            if func.id in scope.nested:
                return ""  # its body is judged with the function's
            if scope.binds(func.id):
                return f"calls {func.id}, which it was given"
            if func.id == "open":
                mode = argument_of(call, 1, "mode")
                reads = mode is None or (isinstance(mode, ast.Constant) and mode.value in OPENS)
                reads = reads and not any(k.arg in (None, "opener") for k in call.keywords)
                return f"open {READ_FILES}" if reads else "open for writing"
            if func.id not in BUILTINS or (func.id == "type" and len(call.args) != 1):
                return func.id
            if func.id == "next" and call.args and self.own(scope, call.args[0]) == NOT_OWN:
                return f"next({_shown(call.args[0])}) changes a value made elsewhere"
            return "" if func.id in KEEPS else self._given(scope, call, func.id)
        if isinstance(func, ast.Attribute):
            return self._method(scope, call, func)
        return f"calls {_shown(func)}"

    def _named_call(self, scope: Scope, call: ast.Call, name: str) -> str:
        found = self.definition(name)
        if found is not None:
            return self.follow(*found)
        if name == ARCHIVE and self._in_memory(scope, call):
            return ""
        if name in READS_FILES or _path_method(name):
            return f"{name} {READ_FILES}"
        if _pure(name):
            return "" if name in KEEPS else self._given(scope, call, name)
        file, rest = self.tree.module_of(name)
        if isinstance(call.func, ast.Attribute) and file is not None and len(rest) > 1:
            return self._method(scope, call, call.func)  # a method of a module's constant
        return name

    def _given(self, scope: Scope, call: ast.Call, name: str) -> str:
        """A function given to a standard callable may be called by it: one in a place the callable calls is judged as
        that call, and one anywhere else is followed when it is the repository's."""
        called = [k.value for k in call.keywords if k.arg in CALLED_AS]
        if name in CALLED_AT and (argument := argument_of(call, CALLED_AT[name], "")) is not None:
            called.append(argument)
        for value in called:
            may_run = isinstance(value, (ast.Name, ast.Attribute, ast.Subscript)) and not self._is_text(scope, value)
            if may_run and (why := self.call(scope, ast.Call(func=value, args=[], keywords=[]))):
                return why
        for value in (*call.args, *(k.value for k in call.keywords)):
            if isinstance(value, ast.Lambda):
                if why := self.effect(Scope(scope.file, _as_function(value)), value.body):
                    return why
                continue
            for name in sorted(self.named(scope, value)):
                found = self.definition(name)
                if found is not None and (why := self.follow(*found)):
                    return why
        return ""

    def _method(self, scope: Scope, call: ast.Call, func: ast.Attribute) -> str:
        name, plain = func.attr, self._is_text(scope, func.value)
        called = f"{_shown(func.value)}.{name}"  # the method's name whole, after its value's text
        if is_dunder(name) and isinstance(func.value, ast.Call) and chain_of(func.value.func) == "super":
            return ""  # the base classes are followed with the class
        if name in ON_OWN and not (name in METHODS and plain):
            if self.own(scope, func.value) == NOT_OWN:
                return f"{called} changes a value made elsewhere"
            return self._given(scope, call, name)
        if (
            not (plain or self._is_standard(scope, func.value)) and name in self.methods
        ):  # a class of the repository may be the one called
            if why := next((why for f, m in self.methods[name] if (why := self.follow(f, m))), ""):
                return why
            return self._given(scope, call, name)
        if name == "replace" and (plain or len(call.args) > 1 or (not call.args and call.keywords)):
            return ""
        if name in FILE_METHODS and not self._no_path(scope, func.value):
            return f"{called}() {READ_FILES}"
        return self._given(scope, call, name) if name in METHODS else f"{called}()"

    def _no_path(self, scope: Scope, node: ast.expr, depth: int = 0) -> bool:
        """Known to be no path, so a path's method name on it reads no file: text, a display, or a match of a regular
        expression; a name bound to one at the top of the module, or to each match of re.finditer in a comprehension."""
        if depth > 8:  # names given each other: not known
            return False
        if self._is_text(scope, node):
            return True
        match node:
            case ast.Dict() | ast.List() | ast.Set() | ast.Tuple() | ast.ListComp() | ast.SetComp() | ast.DictComp():
                return True
            case ast.Call(func=ast.Attribute(value=ast.Call() as pattern, attr=attr)) if attr in PATTERN_MATCHES:
                return self.named(scope, pattern.func) == {"re.compile"}
            case ast.Call(func=func):
                named = self.named(scope, func)
                return bool(named) and named <= MATCHES
            case ast.Name(id=name):
                if self._each_match(scope, node):
                    return True
                values = scope.file.values.get(name, []) if scope.function is None else []
                return bool(values) and all(v is not None and self._no_path(scope, v, depth + 1) for v in values)
        return False

    def _each_match(self, scope: Scope, node: ast.Name) -> bool:
        """The name a comprehension gives each match that re.finditer, or a compiled pattern's finditer, finds."""
        here: ast.AST | None = node
        while (here := scope.file.parent.get(here)) is not None:
            if isinstance(here, COMPREHENSIONS):
                for generator in here.generators:
                    if isinstance(generator.target, ast.Name) and generator.target.id == node.id:
                        match generator.iter:
                            case ast.Call(func=ast.Attribute(value=ast.Call() as pattern, attr="finditer")):
                                return self.named(scope, pattern.func) == {"re.compile"}
                            case ast.Call(func=func):
                                return self.named(scope, func) == {"re.finditer"}
                        return False
        return False

    def _is_text(self, scope: Scope, node: ast.expr, depth: int = 0) -> bool:
        """Known to be a string, bytes or number: a constant, text made from one, or a name bound to one."""
        if depth > 8:
            return False
        match node:
            case ast.Constant() | ast.JoinedStr():
                return True
            case ast.BinOp(left=left):
                return self._is_text(scope, left, depth + 1)
            case ast.Call(func=ast.Attribute(value=value, attr=attr)):
                return attr in ("replace", "format", "join", "strip") and self._is_text(scope, value, depth + 1)
            case ast.Name() | ast.Attribute():
                values = [self._constant(name) for name in self.named(scope, node)]
                return bool(values) and all(
                    v is not None and self._is_text(Scope(v[0]), v[1], depth + 1) for v in values
                )
        return False

    def _is_standard(self, scope: Scope, node: ast.expr) -> bool:
        """Known to be no instance of a repository class: made by a standard callable, or a part of such a value."""
        match node:
            case ast.Constant() | ast.JoinedStr() | ast.Dict() | ast.List() | ast.Set() | ast.Tuple():
                return True
            case ast.Call(func=func):
                named = self.named(scope, func)
                by_value = isinstance(func, ast.Attribute) and self._is_standard(scope, func.value)
                return by_value or bool(named and all(map(_pure, named)))
            case ast.Attribute(value=value):
                return self._is_standard(scope, value)
        return self._is_text(scope, node)

    def _constant(self, dotted: str) -> tuple[File, ast.expr] | None:
        """The one value a module's top-level name is assigned."""
        file, rest = self.tree.module_of(dotted)
        values = file.values.get(rest[0], []) if file is not None and len(rest) == 1 else []
        return (file, values[0]) if len(values) == 1 and values[0] is not None else None

    def own(self, scope: Scope, node: ast.expr, seen: frozenset[str] = frozenset()) -> int:
        """How far a value is the scope's own: DEEP, OWN or NOT_OWN, which is also the answer of a walk that gives
        up."""
        self.steps = self.steps + 1 if self.depth else 1
        if self.steps > WALK_STEPS or self.depth > WALK_DEPTH:
            return NOT_OWN
        self.depth += 1
        try:
            return self._own(scope, node, seen)
        finally:
            self.depth -= 1

    def _own(self, scope: Scope, node: ast.expr, seen: frozenset[str]) -> int:
        def least(nodes: Iterable[ast.expr | None]) -> int:
            return min((self.own(scope, n, seen) for n in nodes if n is not None), default=DEEP)

        match node:
            case ast.Constant() | ast.JoinedStr() | ast.Compare() | ast.UnaryOp() | ast.Lambda():
                return DEEP
            case ast.BinOp() | ast.List() | ast.Tuple() | ast.Set():
                parts = [node.left, node.right] if isinstance(node, ast.BinOp) else node.elts
                return max(OWN, least(parts))
            case ast.Dict(keys=keys, values=values):
                return max(OWN, least([*keys, *values])) if None not in keys else OWN
            case ast.ListComp() | ast.SetComp() | ast.DictComp() | ast.GeneratorExp():
                return OWN
            case ast.IfExp(body=body, orelse=orelse):
                return least([body, orelse])
            case ast.BoolOp(values=values):
                return least(values)
            case ast.NamedExpr(value=value) | ast.Starred(value=value):
                return self.own(scope, value, seen)
            case ast.Subscript(value=value) | ast.Attribute(value=value):
                return DEEP if self.own(scope, value, seen) == DEEP else NOT_OWN
            case ast.Call():
                return self._made(scope, node, seen)
            case ast.Name(id=name):
                return self._own_name(scope, name, seen)
        return NOT_OWN

    def _own_name(self, scope: Scope, name: str, seen: frozenset[str]) -> int:
        if name in seen:
            return DEEP  # `x = x.strip()`: the other values decide
        if scope.function is None:
            values = scope.file.values.get(name, [])
            known = [v for v in values if v is not None]
            if name in scope.file.names or not values or len(known) < len(values) - self._augmented(scope.file, name):
                return NOT_OWN
            return min(self.own(scope, v, seen | {name}) for v in known) if known else NOT_OWN
        if name in scope.parameters or name in scope.unknown or name not in scope.assigned:
            return NOT_OWN
        least = DEEP
        for value, iterated in scope.assigned[name]:
            own = self.own(scope, value, seen | {name})
            least = min(least, own if not iterated or own == DEEP else NOT_OWN)
        held = [value for other in scope.same(name) for value in scope.holds.get(other, ())]
        if any(self.own(scope, value, seen | {name}) != DEEP for value in held):
            return min(least, OWN)
        return least

    @staticmethod
    def _augmented(file: File, name: str) -> int:
        return sum(
            isinstance(s, ast.AugAssign) and isinstance(s.target, ast.Name) and s.target.id == name
            for s in file.tree.body
        )

    def _made(self, scope: Scope, call: ast.Call, seen: frozenset[str]) -> int:
        """A call's result is the caller's own when the callee makes a new value."""
        func, dotted = call.func, self.named(scope, call.func)
        if dotted:
            if dotted <= MAKERS or (dotted == {ARCHIVE} and self._in_memory(scope, call)):
                return DEEP
            return min(OWN if _pure(d) else self._returned(d, seen) for d in dotted)
        if isinstance(func, ast.Name) and not scope.binds(func.id):
            if func.id in ("open", "str", "int", "len", "repr", "bytes", "bytearray"):
                return DEEP
            if func.id in ("enumerate", "reversed", "sorted", "zip", "list", "tuple", "dict", "set"):
                given = [self.own(scope, a, seen) for a in call.args]
                return DEEP if given and min(given) == DEEP else OWN
            return NOT_OWN
        if isinstance(func, ast.Attribute):
            base = self.own(scope, func.value, seen)
            if func.attr in ("items", "keys", "values", "get", "setdefault", "pop", "read"):
                return DEEP if base == DEEP else NOT_OWN
            text = func.attr in ("decode", "encode", "format", "getvalue", "join", "replace", "split", "strip")
            return DEEP if text else OWN if func.attr == "copy" else NOT_OWN
        return NOT_OWN

    def _in_memory(self, scope: Scope, call: ast.Call) -> bool:
        """A ZipFile over a buffer the same function made, so no file is written."""
        buffer = call.args[0] if call.args else None
        made = scope.assigned.get(buffer.id, []) if isinstance(buffer, ast.Name) else []
        return (
            bool(made)
            and self.own(scope, buffer) == DEEP
            and all(
                isinstance(v, ast.Call) and self.named(scope, v.func) == {"io.BytesIO"} and not iterated
                for v, iterated in made
            )
        )

    def _returned(self, dotted: str, seen: frozenset[str]) -> int:
        """What a repository function returns, when every `return` gives a value it made."""
        found = self.definition(dotted)
        if found is None or dotted in seen:
            return NOT_OWN
        file, node = found
        if isinstance(node, ast.ClassDef):
            return OWN
        scope = Scope(file, node)
        returned = [n.value for n in ast.walk(node) if isinstance(n, ast.Return) and n.value is not None]
        return min((self.own(scope, value, frozenset({dotted})) for value in returned), default=NOT_OWN)

    def follow(self, file: File, node: ast.AST) -> str:
        """Why calling a repository function, or making an instance of a class, has an effect."""
        key = (file.module, node.lineno)
        if key in self.done:
            return self.done[key]
        self.done[key] = ""  # a recursive call adds nothing of its own
        why = self._made_class(file, node) if isinstance(node, ast.ClassDef) else self._function(file, node)
        where = f"{file.module}.{file.qualname(node)}"
        self.done[key] = why and (why if " in gate." in why else f"{why} in {where}")
        return self.done[key]

    def _made_class(self, file: File, node: ast.ClassDef) -> str:
        """An instance runs `__init__`; what else Python calls by itself (an operator, a hash, a format) may follow."""
        scope = Scope(file)
        for decorator in node.decorator_list:
            if why := self.decorator(scope, decorator):
                return why
        for s in node.body:
            by_itself = isinstance(s, FUNCTIONS) and is_dunder(s.name) and s.name not in EXPLICIT
            if by_itself and (why := self.follow(file, s)):
                return why
            if isinstance(s, ast.AnnAssign) and s.value is not None and (why := self.effect(scope, s.value)):
                return why  # a dataclass field's default_factory
        for base in node.bases:
            for name in self.named(scope, base):
                if self.definition(name) is None and not within(name, BASES):
                    return f"base class {name}"
        for base_file, base in self.bases(file, node):
            if base is None:
                return "a base class the check cannot read"
            if why := self.follow(base_file, base):
                return why
        return ""

    def _function(self, file: File, node: ast.AST) -> str:
        scope = Scope(file, node)
        for decorator in node.decorator_list:
            chain = chain_of(decorator)
            if chain.rpartition(".")[2] not in ("setter", "deleter") and (
                why := self.decorator(Scope(file), decorator)
            ):
                return why
        for s in node.body:
            for n in ast.walk(s):
                if why := self._changes(scope, n) or self._makes(scope, n):
                    return why
            if why := self.effect(scope, s):
                return why
        return ""

    def _makes(self, scope: Scope, node: ast.AST) -> str:
        """Why a def or class inside a followed function runs code as it is made."""
        if not isinstance(node, DEFINITIONS):
            return ""
        why = next((why for d in node.decorator_list if (why := self.decorator(scope, d))), "")
        return why or (self.subclassing(scope, node) if isinstance(node, ast.ClassDef) else "")

    def _changes(self, scope: Scope, node: ast.AST) -> str:
        """Why a statement or a target of a followed function reaches outside the function."""
        match node:
            case ast.Global():
                return f"global {', '.join(node.names)}"
            case ast.Attribute(value=ast.Name(id="self"), ctx=ast.Store()) if scope.function.name in (
                "__init__",
                "__post_init__",
                "__setstate__",
            ):
                return ""
            case (
                ast.Attribute(value=value, ctx=ast.Store() | ast.Del())
                | ast.Subscript(value=value, ctx=ast.Store() | ast.Del())
            ):
                return "" if self.own(scope, value) != NOT_OWN else f"stores {_shown(node)}"
            case ast.AugAssign(target=ast.Name(id=name)):
                return "" if self.own(scope, ast.Name(id=name)) != NOT_OWN else f"changes {name} in place"
            case ast.With(items=items) | ast.AsyncWith(items=items):
                for item in items:
                    if self.own(scope, item.context_expr) != DEEP:
                        return f"with {_shown(item.context_expr)}"
        return ""


def _as_function(node: ast.Lambda) -> ast.FunctionDef:
    """A lambda as the def it stands for."""
    body = [ast.Return(value=node.body, lineno=node.lineno, col_offset=0)]
    return ast.FunctionDef(name="<lambda>", args=node.args, body=body, decorator_list=[], lineno=node.lineno)


class SetUp:
    """Clauses 1d and 4 over one test module: what it does as it loads, its values apart."""

    def __init__(self, reach: Reach) -> None:
        self.reach, self.file = reach, reach.file

    def package(self) -> Iterator[Finding]:
        body = self.file.tree.body
        rest = body[1:] if body and isinstance(body[0], ast.Expr) and _is_text(body[0].value) else body
        for statement in rest[:1]:
            yield self.reach.finding(statement, "1d", "a test package's __init__.py holds only a docstring")

    def module_names(self) -> Iterator[Finding]:
        """Every binding of a name read on the module, in any form."""
        bound = [pair for statement in self.file.tree.body for pair in bindings(statement)]
        bound += [(name, n) for n in self.file.nodes if isinstance(n, ast.Global) for name in n.names]
        for name, node in bound:
            if name in HARNESS or is_dunder(name):
                yield self._whole_module(node, name)
        for node in self.file.nodes:
            named = isinstance(node, ast.Attribute) and node.attr in MODULE_CLEANUPS
            if named or (isinstance(node, ast.Name) and node.id in MODULE_CLEANUPS):
                yield self._whole_module(node, node.attr if isinstance(node, ast.Attribute) else node.id)

    def _whole_module(self, node: ast.AST, name: str) -> Finding:
        return self.reach.finding(node, "4", f"{name} is set-up for the whole module; put it in the test's class")

    def statements(self, body: Sequence[ast.stmt], at_top: bool = True) -> Iterator[Finding]:
        for s in body:
            if isinstance(s, ast.ClassDef):
                yield from self.statements(s.body, at_top=False)
            elif not (_only_binds(s) or (at_top and is_main_block(s))):
                text = "this statement runs as the module loads; move it into a test or a class's setUp"
                yield self.reach.finding(s, "4", text)
