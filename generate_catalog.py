"""Build a reproducible CLI index from the official Search Ads reference."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import ssl
import urllib.request

ROOT = "https://naver.github.io/searchad-apidoc/"
TARGET = Path(__file__).with_name("catalog.json")


def command(method, template):
    route = template.split("{?")[0].split("?")[0]
    parts = route.removeprefix("/ncc").removeprefix("/tool").strip("/").split("/")
    group = parts[0]
    last = parts[-1]
    if group.endswith("estimate"):
        return group, parts[1]
    if group == "billing":
        return "bizmoney", "get" if last == "bizmoney" else last
    if group == "stats":
        return group, "by-type" if "statType" in template else "by-ids" if "{?ids," in template else "get"
    if group == "brand-new":
        group = "brand-contracts"
    if group == "managedKeyword":
        return "managed-keywords", "list" if method == "GET" else "lookup"
    if group == "inspect-history":
        return group, "get" if method == "GET" else "lookup"
    if group == "file":
        return "documents", "upload"
    if group == "bill-recipient-histories":
        return group, "latest"
    if last in ("members", "child-ad-accounts", "inspect"):
        return group, last
    if last == "restricted-keywords":
        group = last
    if group == "ads" and method == "PUT" and last == "ads":
        return group, "copy"
    if group == "criterion":
        return group, "list" if method == "GET" else "bid-weight" if last == "bidWeight" else "update"
    if group == "shared-budgets" and last in ("adgroups", "campaigns"):
        return group, "exclude-" + last
    if group in ("adgroups", "campaigns") and "/shared-budgets/{" in route:
        return group, "by-shared-budget"
    group = {"document": "documents", "analyticses": "analytics"}.get(group, group)
    if method == "GET":
        if last.startswith("{"):
            return group, "get"
        key = template.partition("{?")[2].split(",")[0].rstrip("}")
        return group, {"ids": "by-ids", "nccLabelId": "by-label", "nccCampaignId": "by-campaign",
                       "ownerId": "by-owner", "ownerIds": "by-owners", "nccAdgroupId": "by-adgroup",
                       "adgroupId": "by-adgroup", "channelTp": "by-type"}.get(key, "list")
    if method == "DELETE":
        return group, "delete-many" if "{?ids}" in template else "delete" if last.startswith("{") else "delete-all"
    if method == "PUT":
        if group == "adgroups" and "{?fields}" in template:
            return group, "update-fields"
        return group, "update-many" if not last.startswith("{") and "{?fields}" in template else "update"
    if method == "POST":
        return group, "create"
    raise ValueError(template)


def schema(raw):
    result = {key: raw[key] for key in ("type", "format", "enum", "required", "$ref") if key in raw}
    if "items" in raw:
        result["items"] = schema(raw["items"])
    if "properties" in raw:
        result["properties"] = {k: schema(v) for k, v in raw["properties"].items()}
    for flag in re.findall(r"#(required|hidden)-(create|update)", raw.get("description", "")):
        result["-".join(flag)] = True
    return result


def build(read):
    catalog = {"source": ROOT, "sources": {}, "operations": {}, "definitions": {}, "hidden": []}
    files = re.findall(r"assets/json/[\w-]+\.json", read("app/config.js").decode())
    if not files:
        raise ValueError("No reference files")
    for file in files:
        content = read(file)
        doc = json.loads(content)
        name = Path(file).stem
        catalog["sources"][name] = hashlib.sha256(content).hexdigest()
        definitions = {}
        for template, methods in doc["paths"].items():
            template = template.removeprefix("/api")
            for key, op in methods.items():
                method = key.upper()
                if "#hidden" in op.get("description", "").split():
                    catalog["hidden"].append(method + " " + template)
                    continue
                group, action = command(method, template)
                label = group + " " + action
                assert label not in catalog["operations"], label
                route = template.split("{?")[0].split("?")[0]
                readonly = method == "GET" or (method == "POST" and group in {
                    "estimate", "npc-estimate", "npla-estimate", "managed-keywords", "inspect-history"})
                entry = {"source": name, "method": method, "path": route, "template": template,
                         "effect": "read" if readonly else "delete" if method == "DELETE" else "write", "params": []}
                for p in op.get("parameters", []):
                    loc, param = p["in"], p["name"]
                    assert loc in ("path", "query", "body", "formData")
                    if loc == "body":
                        body = schema(p.get("schema", {"type": "array", "items": {"type": "string"}}))
                        entry["body"] = body
                        pending = re.findall(r"#/definitions/([^\"]+)", json.dumps(body))
                        while pending:
                            ref = pending.pop()
                            if ref not in definitions and ref in doc["definitions"]:
                                definitions[ref] = schema(doc["definitions"][ref])
                                pending.extend(re.findall(r"#/definitions/([^\"]+)", json.dumps(definitions[ref])))
                        continue
                    item = {"name": param, "in": loc, "type": p.get("type", "string"),
                            "required": bool(p.get("required")) or loc == "path"}
                    if p.get("enum"):
                        item["enum"] = [x.strip("'") for x in p["enum"]]
                    if "?type=" in template and param == "type":
                        item["default"] = template.split("?type=")[1]
                    entry["params"].append(item)
                catalog["operations"][label] = entry
        if definitions:
            catalog["definitions"][name] = definitions
    return catalog


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--spec-dir", type=Path)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()

    context = ssl.create_default_context()
    if Path("/etc/ssl/cert.pem").is_file():
        context.load_verify_locations("/etc/ssl/cert.pem")

    def read(file):
        if args.spec_dir:
            return (args.spec_dir / Path(file).name).read_bytes()
        with urllib.request.urlopen(ROOT + file, timeout=20, context=context) as response:
            return response.read()

    data = build(read)
    text = json.dumps(data, sort_keys=True, ensure_ascii=False, indent=2) + "\n"
    if args.check:
        if text != TARGET.read_text(encoding="utf-8"):
            raise SystemExit("공식 명세와 명령 목록이 다릅니다.")
    else:
        TARGET.write_text(text, encoding="utf-8")
    print(len(data["operations"]), "개 공개 작업 확인")


if __name__ == "__main__":
    main()
