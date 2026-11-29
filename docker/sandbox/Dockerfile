# The sandbox image: what a model's code and Soloclef's own document
# commands run in. soloclef_sandboxd starts every sandbox from it with its
# own main process (`sleep infinity` under Docker's init), no network, a
# read-only root, tmpfs at /workspace, /tmp and /home/sandbox, and runs
# every command by exec as uid 1000. Nothing in the image is a server: the
# service talks to the Docker daemon, never to a process in here.
#
# What is installed, and who uses it:
#   - LibreOffice (Writer, Calc, Impress, Math; headless, no GUI): a deck's
#     preview, the PDF check of docx/pptx artifacts, a workbook's
#     recalculation (soloclef_assistant/deliverables), and the pdf skill's
#     Office conversions.
#   - poppler-utils: pdfinfo, pdftotext and pdffonts measure every rendered
#     document (deliverables/verify.go).
#   - procps: pkill, which the service uses to stop a timed-out command.
#   - Python with the libraries the document skills name (docker/sandbox/
#     skills) and the usual analysis stack, for the model's own code.
#   - The fonts the deck renderer and the document skills name.
# No Node: nothing in Soloclef or its skills runs JavaScript in a sandbox
# (Word files are written with python-docx), so it was left out (2026-11-23).

# Debian 13 (trixie), pinned by digest so a rebuild is the same image until
# the digest is moved on purpose. Both stages below start from it, so the
# libraries built in the first are for the very Python the second runs.
FROM debian:trixie-slim@sha256:a72b4433de1cf7d6bae0c4cee74d0547f58601a643b3375f070c51600d63b6b2 AS python

# The Python libraries are installed here (Debian's pip puts them under
# /usr/local/lib/python3.13/dist-packages), and only /usr/local is
# copied into the image: pip and its own Debian dependencies stay
# behind. --ignore-installed makes pip bring every dependency itself, even
# one this stage's Debian has (python3-packaging comes with pip), so the
# copied tree is complete on its own. Every version is pinned in
# requirements.txt, so a rebuild installs the same set.
RUN apt-get update \
    && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends python3 python3-pip \
    && rm -rf /var/lib/apt/lists/*
COPY requirements.txt /tmp/requirements.txt
RUN pip install --no-cache-dir --break-system-packages --root-user-action=ignore \
        --ignore-installed -r /tmp/requirements.txt

FROM debian:trixie-slim@sha256:a72b4433de1cf7d6bae0c4cee74d0547f58601a643b3375f070c51600d63b6b2

SHELL ["/bin/bash", "-o", "pipefail", "-c"]

# One apt layer, without recommends: LibreOffice's recommends alone pull in
# Java, a GUI toolkit and dozens of fonts nothing here names.
#
# The fonts:
#   - Carlito and Caladea are the open, metric-compatible twins of Calibri
#     and Cambria. A slide deck is drawn by the API in those two families,
#     its text sized by measuring them (soloclef_studio/deckrender);
#     LibreOffice substitutes them by name when it draws the deck's preview,
#     so the preview, and the layout rules read from it, see exactly the
#     line breaks the renderer measured. Without them LibreOffice falls
#     back to a wider face and every box overflows.
#   - DejaVu: a monospace face, and the fallback for scripts Carlito lacks.
#   - Liberation: metric twins of Arial, Times New Roman and Courier New,
#     which model-written documents name most; the pdf skill offers them.
#   - Noto CJK: Chinese, Japanese and Korean text, in the pdf skill.
#   - OpenSymbol arrives with LibreOffice; it draws list bullets.
#
# libpango, libpangoft2 and libharfbuzz-subset are WeasyPrint's native
# libraries (it loads them at run time, so pip cannot bring them).
RUN apt-get update \
    && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
        fonts-crosextra-caladea \
        fonts-crosextra-carlito \
        fonts-dejavu-core \
        fonts-liberation \
        fonts-noto-cjk \
        libharfbuzz-subset0 \
        libpango-1.0-0 \
        libpangoft2-1.0-0 \
        libreoffice-calc-nogui \
        libreoffice-impress-nogui \
        libreoffice-math-nogui \
        libreoffice-writer-nogui \
        poppler-utils \
        procps \
        python3 \
    && rm -rf /var/lib/apt/lists/*

# Debian's own Python 3.13 reads /usr/local's dist-packages, so `python3`
# on any ordinary PATH has the libraries: one interpreter, nothing to choose
# at start, and no pip in the image (a sandbox has no network to use it).
COPY --from=python /usr/local /usr/local
RUN python3 -c "import docx, matplotlib, numpy, openpyxl, pandas, pypdf, reportlab, weasyprint, xlsxwriter"

# Every family a document names is installed above, so fontconfig's cache
# is built once here (the root is read-only in a sandbox, and the home is
# fresh each time) rather than by the first LibreOffice run in each
# sandbox; the check stops the build if one is missing.
RUN fc-cache -f \
    && for family in Carlito Caladea "DejaVu Sans" "DejaVu Sans Mono" "Liberation Sans" "Noto Sans CJK SC" OpenSymbol; do \
        fc-list : family | grep -Fqi "${family}" || { echo "font ${family} is missing" >&2; exit 1; }; \
    done

# The user commands run as (SOLOCLEF_SANDBOXD_USER 1000:1000). The service
# mounts a tmpfs owned by it at its home, and at /workspace; the directories
# exist in the image so the mounts need nothing made on a read-only root.
RUN groupadd --gid 1000 sandbox \
    && useradd --uid 1000 --gid 1000 --home-dir /home/sandbox --no-create-home --shell /bin/bash sandbox \
    && mkdir -p /home/sandbox /workspace \
    && chown 1000:1000 /home/sandbox /workspace

# The document skills the specialist reads (/opt/skills/<format>/SKILL.md),
# each followed by the shared design rules. A directory without a SKILL.md
# (frontend-design) is only those rules.
COPY skills /tmp/soloclef-skills
RUN mkdir -p /opt/skills \
    && for skill in /tmp/soloclef-skills/*; do \
        test -f "${skill}/SKILL.md" || continue; \
        name="${skill##*/}"; \
        cp -a "${skill}" "/opt/skills/${name}"; \
        cat /tmp/soloclef-skills/frontend-design/DESIGN.md >> "/opt/skills/${name}/SKILL.md"; \
    done \
    && rm -rf /tmp/soloclef-skills

WORKDIR /workspace

# The image's user stays root: the service runs only its keeper as it, with
# every capability dropped, and every command as uid 1000. The service
# replaces this command with its own; it is here so that a plain
# `docker run` of the image behaves like a sandbox.
CMD ["sleep", "infinity"]
