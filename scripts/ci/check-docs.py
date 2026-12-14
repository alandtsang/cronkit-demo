"""Check local Markdown link targets (not remote URLs or heading anchors)."""
import re
from pathlib import Path
from urllib.parse import unquote

root = Path.cwd()
errors = []
for p in [root / "README.md", root / "CHANGELOG.md", *root.glob("docs/**/*.md")]:
    if not p.exists():
        errors.append(str(p))
        continue
    content = p.read_text(encoding="utf-8")
    content = re.sub(r"(?ms)^\s*```.*?^\s*```[^\n]*", "", content)
    for link in re.findall(r"\]\(([^\s)]+)\)", content):
        if re.match(r"^[a-zA-Z][a-zA-Z0-9+.-]*:", link) or link.startswith(("#", "//")):
            continue
        target = unquote(link.split("#", 1)[0])
        if target and not (p.parent / target).exists():
            errors.append(f"{p.relative_to(root)}: {link}")
if errors:
    raise SystemExit("\n".join(errors))
print("Local Markdown links OK")
