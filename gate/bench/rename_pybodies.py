"""The Python proof's removals and body changes (the design note's §3.5 and §3.6), and the reach the test ledger
shares: which helpers only the listed tests reach."""

import ast
from collections.abc import Collection, Mapping

from gate.bench import rename_scopes

DEFINITIONS = (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)


def definitions(body: list[ast.stmt]) -> dict[str, ast.stmt]:
    """Each name a body's def, class or assignment binds, mapped to its statement (an import binds no helper)."""
    found: dict[str, ast.stmt] = {}
    for statement in body:
        if isinstance(statement, DEFINITIONS):
            found[statement.name] = statement
        elif isinstance(statement, (ast.Assign, ast.AnnAssign)):
            targets = statement.targets if isinstance(statement, ast.Assign) else [statement.target]
            for target in targets:
                for node in ast.walk(target):
                    if isinstance(node, ast.Name):
                        found[node.id] = statement
    return found


def object_node(index: Mapping[str, rename_scopes.PyModule], key: str) -> ast.stmt | None:
    """The statement of an object key <module>:<name>[.<member>…]: a module-level def, class or assignment, or a
    member of a class; None when the key names none."""
    module, _, qualname = key.partition(":")
    if module not in index or not qualname:
        return None
    body: list[ast.stmt] = index[module].tree.body
    node: ast.stmt | None = None
    for part in qualname.split("."):
        node = definitions(body).get(part)
        if node is None:
            return None
        body = node.body if isinstance(node, ast.ClassDef) else []
    return node


def root_key(index: Mapping[str, rename_scopes.PyModule], root: str) -> str:
    """A root as an object key: <module>:<qualname> as given, or a test id py:<module>.<Class>.<method> split at the
    longest module prefix the index holds."""
    if not root.startswith("py:"):
        return root
    parts = root.removeprefix("py:").split(".")
    for k in range(len(parts) - 1, 0, -1):
        if ".".join(parts[:k]) in index:
            return f"{'.'.join(parts[:k])}:{'.'.join(parts[k:])}"
    return root


def reached_helpers(modules: Mapping[str, str], roots: Collection[str]) -> frozenset[str]:
    """Every module-level object and class member the roots reach, the roots left out, as <module>:<qualname> keys:
    modules maps a repository path to its text, roots are object keys or py: test ids. A reference reaches the object it
    resolves to (through imports, to the module that defines it); a use of a class reaches every member of it, so a
    fake's method is reached by every test that builds the fake; each reached object's own references are followed."""
    index = rename_scopes.index_modules(dict(modules))
    hierarchy = rename_scopes.Hierarchy(index)
    references: dict[str, dict[ast.expr, rename_scopes.Reference]] = {}
    start = sorted({root_key(index, root) for root in roots})
    reached: set[str] = set()
    pending = [key for key in start if object_node(index, key) is not None]
    walked: set[str] = set()
    while pending:
        key = pending.pop()
        if key in walked:
            continue
        walked.add(key)
        node = object_node(index, key)
        if node is None:
            continue
        module = key.partition(":")[0]
        if module not in references:
            references[module] = rename_scopes.references(dict(index), module, hierarchy)
        found = references[module]
        targets: set[str] = set()
        if isinstance(node, ast.ClassDef) and key not in start:
            targets |= {f"{key}.{name}" for name in definitions(node.body)}
        for inner in ast.walk(node):
            reference = found.get(inner) if isinstance(inner, ast.expr) else None
            if isinstance(reference, rename_scopes.Binding) and reference.holder < 0:
                target = f"{reference.module}:{'.'.join((*reference.scope, reference.name))}"
                if object_node(index, target) is not None:
                    targets.add(target)
        for target in sorted(targets - walked):
            reached.add(target)
            pending.append(target)
    return frozenset(reached - set(start))
