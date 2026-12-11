"""Writes the two manuals from docs/src/rakovodstvo.html.

The source marks what only the operator (Super Admin and Manager) reads with
<!--op-->...<!--/op--> and what is said only to clients with
<!--cl-->...<!--/cl-->. Each copy drops the other's parts, numbers its
chapters 1, 2, 3..., moves the "раздел N" references with them and fills the
contents. The copies go next to the source (docs/src/gen-*.html, not kept in
git) for printing to PDF:

    python docs/build_manuals.py
"""
import html
import pathlib
import re
import sys

SRC = pathlib.Path(__file__).parent / "src"
COPIES = {"operator": ("op", "cl"), "klient": ("cl", "op")}


def build(text: str, keep: str, drop: str) -> str:
    text = re.sub(rf"<!--{drop}-->.*?<!--/{drop}-->", "", text, flags=re.S)
    text = re.sub(rf"<!--/?{keep}-->", "", text)
    if re.search(r"<!--/?(op|cl)-->", text):
        sys.exit(f"{keep}: a marker is left over, check the pairs")

    numbers = {}
    titles = []

    def chapter(m):
        numbers[m.group(1)] = str(len(numbers) + 1)
        title = re.sub(r"<[^>]+>", "", m.group(2))
        # The contents leave out who may use a chapter: "Логове (Супер Админ)".
        titles.append(re.sub(r"\s*\([^)]*\)$", "", html.unescape(title)).strip())
        return f"<h2>{numbers[m.group(1)]}. {m.group(2)}</h2>"

    text = re.sub(r"<h2>(\d+)\. (.*?)</h2>", chapter, text)

    def ref(m):
        # A reference to the installation guide keeps its own number.
        if "Сглобяване" in text[max(0, m.start() - 80):m.start()]:
            return m.group(0)
        if m.group(1) not in numbers:
            sys.exit(f"{keep}: раздел {m.group(1)} is not in this copy")
        return "раздел " + numbers[m.group(1)]

    text = re.sub(r"раздел (\d+)", ref, text)
    toc = "\n".join(f"  <li>{html.escape(t)}</li>" for t in titles)
    return text.replace('<ol class="toc"></ol>', f'<ol class="toc">\n{toc}\n</ol>')


def main():
    text = (SRC / "rakovodstvo.html").read_text(encoding="utf-8")
    for name, (keep, drop) in COPIES.items():
        out = SRC / f"gen-{name}.html"
        out.write_text(build(text, keep, drop), encoding="utf-8")
        print(out)


if __name__ == "__main__":
    main()
