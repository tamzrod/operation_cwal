"""E37 Kestrel contract-based test checker (standard library only).

Candidate for V3-P004 / V3-ROAD-005. AB02 B accidentally froze the exact
response keys in two tests; a later required field broke both and those
tests are immutable. This module therefore defaults to *required subset*
semantics: a record passes when it contains every required key with the
precise type and value constraints the contract declares. Exact key sets
are enforced only for explicitly cited closed contracts, so a contract can
never accidentally freeze keys.

Public API (JSON-compatible and deterministic; reusable by the later
Kestrel runner):

``compile_spec(spec)``
    Validate a spec object and return it unchanged. Raises
    ``ContractSpecError`` on any malformed spec, including cyclic ones.

``check(record, spec)``
    Validate a record (object) against a spec. Returns the JSON-compatible
    dict ``{"contract": name-or-null, "ok": bool, "errors": [...]}`` where
    every error is ``{"path", "code", "expected", "actual", "message"}``
    (all strings; ``path`` is dotted and ``""`` is the root). Errors are
    sorted by ``(path, code, message)`` so output never depends on dict
    insertion order.

``guidance(result)``
    Render deterministic, model-visible guidance text from a ``check``
    result: one stable line per error plus a trailing summary.

Spec grammar (all objects JSON-compatible):

    {"contract": <optional non-empty str>,
     "fields": {<name>: <field spec>, ...},    # the required subset
     "closed": <optional bool, default False>,
     "citation": <non-empty str, required when closed>}

``citation`` is meaningful only with ``closed``; a closed contract without
a citation is rejected as malformed.

Field specs: ``{"type": "bool"|"int"|"float"|"str"|"list"|"record", ...}``

    any type:   optional "choices": non-empty list of exact allowed values
                (type-aware: True never matches 1)
    int/float:  optional numeric "min"/"max" bounds, inclusive, min <= max
    list:       optional "items" field spec and non-negative int
                "min_items"/"max_items" with min_items <= max_items
    record:     required "fields" (same grammar) and optional
                "closed"/"citation" (recursive)

Type strictness: bool is distinct from int, and int is distinct from
float. Unknown keys in any spec object are rejected as malformed, and a
type mismatch short-circuits that field's value checks.
"""

__all__ = ["ContractSpecError", "compile_spec", "check", "guidance"]

_TOP_KEYS = ("contract", "fields", "closed", "citation")
_TYPES = ("bool", "int", "float", "str", "list", "record")
_NUMERIC = ("int", "float")
_FIELD_KEYS = {
    "bool": ("type", "choices"),
    "int": ("type", "choices", "min", "max"),
    "float": ("type", "choices", "min", "max"),
    "str": ("type", "choices"),
    "list": ("type", "choices", "items", "min_items", "max_items"),
    "record": ("type", "fields", "closed", "citation"),
}


class ContractSpecError(ValueError):
    """Raised when a contract spec is malformed (typos, cycles, unclosed)."""


def _type_name(value):
    if value is None:
        return "null"
    if isinstance(value, bool):
        return "bool"
    if isinstance(value, int):
        return "int"
    if isinstance(value, float):
        return "float"
    if isinstance(value, str):
        return "str"
    if isinstance(value, list):
        return "list"
    if isinstance(value, dict):
        return "object"
    return type(value).__name__


def _join(prefix, name):
    return name if not prefix else prefix + "." + name


def _error(path, code, expected, actual, message):
    return {
        "path": path,
        "code": code,
        "expected": expected,
        "actual": actual,
        "message": message,
    }


def compile_spec(spec, _seen=None):
    """Validate ``spec`` and return it unchanged; raise on malformed input."""
    if not isinstance(spec, dict):
        raise ContractSpecError("spec must be an object")
    seen = set() if _seen is None else _seen
    if id(spec) in seen:
        raise ContractSpecError("spec must not be cyclic")
    seen = seen | {id(spec)}
    for key in spec:
        if key not in _TOP_KEYS:
            raise ContractSpecError("unknown spec key %r" % (key,))
    if "contract" in spec:
        name = spec["contract"]
        if not isinstance(name, str) or not name:
            raise ContractSpecError("'contract' must be a non-empty string")
    closed = spec.get("closed", False)
    if not isinstance(closed, bool):
        raise ContractSpecError("'closed' must be a bool")
    if closed and "citation" not in spec:
        raise ContractSpecError("'closed' requires a 'citation'")
    if "citation" in spec:
        citation = spec["citation"]
        if not closed:
            raise ContractSpecError("'citation' requires 'closed': true")
        if not isinstance(citation, str) or not citation:
            raise ContractSpecError("'citation' must be a non-empty string")
    fields = spec.get("fields")
    if not isinstance(fields, dict):
        raise ContractSpecError("'fields' must be an object")
    for name, field in fields.items():
        if not isinstance(name, str) or not name:
            raise ContractSpecError("field names must be non-empty strings")
        _compile_field(name, field, seen)
    return spec


def _compile_field(path, field, seen):
    if not isinstance(field, dict):
        raise ContractSpecError("field %r must be an object" % (path,))
    if id(field) in seen:
        raise ContractSpecError("field %r must not be cyclic" % (path,))
    seen = seen | {id(field)}
    ftype = field.get("type")
    if ftype not in _TYPES:
        raise ContractSpecError(
            "field %r has unknown type %r" % (path, ftype))
    for key in field:
        if key not in _FIELD_KEYS[ftype]:
            raise ContractSpecError(
                "field %r: key %r not allowed for type %r"
                % (path, key, ftype))
    if "choices" in field:
        choices = field["choices"]
        if not isinstance(choices, list) or not choices:
            raise ContractSpecError(
                "field %r: 'choices' must be a non-empty list" % (path,))
    if ftype in _NUMERIC:
        bounds = {}
        for key in ("min", "max"):
            if key in field:
                value = field[key]
                if isinstance(value, bool) or not isinstance(value, (int, float)):
                    raise ContractSpecError(
                        "field %r: %r must be numeric" % (path, key))
                bounds[key] = value
        if "min" in bounds and "max" in bounds and bounds["min"] > bounds["max"]:
            raise ContractSpecError("field %r: 'min' exceeds 'max'" % (path,))
    if ftype == "list":
        if "items" in field:
            _compile_field(path + "[]", field["items"], seen)
        for key in ("min_items", "max_items"):
            if key in field:
                value = field[key]
                if isinstance(value, bool) or not isinstance(value, int) or value < 0:
                    raise ContractSpecError(
                        "field %r: %r must be a non-negative int" % (path, key))
        if ("min_items" in field and "max_items" in field
                and field["min_items"] > field["max_items"]):
            raise ContractSpecError(
                "field %r: 'min_items' exceeds 'max_items'" % (path,))
    if ftype == "record":
        nested = {"fields": field.get("fields")}
        if "closed" in field:
            nested["closed"] = field["closed"]
        if "citation" in field:
            nested["citation"] = field["citation"]
        compile_spec(nested, seen)
    return field


def _matches_type(value, ftype):
    if ftype == "bool":
        return isinstance(value, bool)
    if ftype == "int":
        return isinstance(value, int) and not isinstance(value, bool)
    if ftype == "float":
        return isinstance(value, float)
    if ftype == "str":
        return isinstance(value, str)
    if ftype == "list":
        return isinstance(value, list)
    return isinstance(value, dict)


def _choice_match(value, choices):
    for choice in choices:
        if type(value) is type(choice) and value == choice:
            return True
    return False


def _check_object(record, prefix, fields, closed, errors):
    if not isinstance(record, dict):
        actual = _type_name(record)
        errors.append(_error(
            prefix, "record_not_object", "object", actual,
            "expected an object, got %s" % actual))
        return
    for name in sorted(fields):
        if name not in record:
            errors.append(_error(
                _join(prefix, name), "missing_key", "present", "absent",
                "required key %r is missing" % name))
    if closed:
        for name in sorted(record, key=repr):
            if name not in fields:
                errors.append(_error(
                    _join(prefix, name), "unexpected_key",
                    "one of the contract keys", "present",
                    "key %r is not allowed by the closed contract" % name))
    for name in sorted(fields):
        if name in record:
            _check_value(record[name], fields[name], _join(prefix, name), errors)


def _check_value(value, field, path, errors):
    ftype = field["type"]
    if ftype == "record":
        _check_object(value, path, field["fields"],
                      field.get("closed", False), errors)
        return
    if not _matches_type(value, ftype):
        actual = _type_name(value)
        errors.append(_error(
            path, "type_mismatch", ftype, actual,
            "expected %s, got %s" % (ftype, actual)))
        return
    if "min" in field or "max" in field:
        low = field.get("min")
        high = field.get("max")
        if (low is not None and value < low) or (high is not None and value > high):
            errors.append(_error(
                path, "out_of_range",
                "value in [%r, %r]" % (low, high), repr(value),
                "value %r is outside the allowed range" % (value,)))
    if "choices" in field and not _choice_match(value, field["choices"]):
        errors.append(_error(
            path, "value_not_allowed",
                "one of %r" % (field["choices"],), repr(value),
            "value %r is not among the allowed choices" % (value,)))
    if ftype == "list":
        items = field.get("items")
        low = field.get("min_items")
        high = field.get("max_items")
        if low is not None and len(value) < low:
            errors.append(_error(
                path, "list_too_short", "at least %d item(s)" % low,
                str(len(value)),
                "list holds %d item(s), fewer than %d required"
                % (len(value), low)))
        if high is not None and len(value) > high:
            errors.append(_error(
                path, "list_too_long", "at most %d item(s)" % high,
                str(len(value)),
                "list holds %d item(s), more than %d allowed"
                % (len(value), high)))
        if items is not None:
            for index, item in enumerate(value):
                _check_value(item, items, "%s[%d]" % (path, index), errors)


def check(record, spec):
    """Check ``record`` against ``spec``; return a JSON-compatible result."""
    compile_spec(spec)
    errors = []
    _check_object(record, "", spec["fields"], spec.get("closed", False), errors)
    errors.sort(key=lambda item: (item["path"], item["code"], item["message"]))
    return {
        "contract": spec.get("contract"),
        "ok": not errors,
        "errors": errors,
    }


def guidance(result):
    """Render deterministic model-visible guidance for a ``check`` result."""
    lines = []
    name = result.get("contract")
    if name:
        lines.append("Contract %r guidance:" % name)
    else:
        lines.append("Contract guidance:")
    errors = result.get("errors") or []
    if result.get("ok"):
        lines.append("- all required fields satisfied")
    else:
        for error in errors:
            lines.append("- %s: %s" % (error["path"] or "<root>", error["message"]))
    lines.append("%d error(s)" % len(errors))
    return "\n".join(lines)