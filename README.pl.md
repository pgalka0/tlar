# TLAR — Tinder Like Agent Reviewer

🇬🇧 [English](README.md) · 🇵🇱 Polski

Przegląd architektury PR-a w kilka minut, karta po karcie, w terminalu.

TLAR bierze diff brancha (albo PR-a), prosi Claude Code o wyciągnięcie z niego **konceptów**
(nowy worker, repozytorium, zależność, kontrakt…) i ocenę każdego z nich względem **docs zespołu**
(CLAUDE.md, rules, skille, ADR-y). Ty przesuwasz: lubię / nie lubię (z powodem) / ★ „to ma być
wzorzec”. Na końcu TLAR zapisuje raport `.md` dla agenta kodującego i commituje go na branch.

Opis produktu i decyzje: [docs/PRODUCT.md](docs/PRODUCT.md).

---

## 1. Setup (raz)

### Wymagania

| Narzędzie | Po co | Sprawdź |
|---|---|---|
| Go (wersja z `go.mod`) | budowanie | `go version` |
| Claude Code, zalogowany | analiza diffa | `claude --version` |
| git | diff, commit raportu | `git --version` |
| gh, zalogowany | wykrywanie PR-a, `--pr N` | `gh auth status` |

`gh` jest opcjonalny: bez niego TLAR porówna branch z `base` z configu, tylko nie będzie znał
numeru PR-a.

**Koszt**: analiza idzie przez Twoje konto Claude Code. Średni PR (~30 plików) to 1–3 minuty
i ok. $1 zużycia. Talia jest cache'owana per diff, więc ponowne otwarcie tych samych zmian jest
natychmiastowe i darmowe.

### Instalacja

```bash
go install github.com/pgalka0/tlar/cmd/tlar@latest   # binarka trafia do $(go env GOPATH)/bin
tlar version
```

Katalog `$(go env GOPATH)/bin` musi być w `PATH`. Ze źródeł:

```bash
git clone https://github.com/pgalka0/tlar.git && cd tlar
make install          # buduje i kopiuje do ~/.local/bin (zmień: make install BIN=/usr/local/bin)
```

Aktualizacja: ponowne `go install …@latest` albo `git pull && make install`.

### Config w projekcie

W root repozytorium, które chcesz przeglądać:

```bash
tlar init             # tworzy .tlar.yaml z komentarzami
```

Bez `.tlar.yaml` też działa (rozsądne domyślne), ale warto ustawić przynajmniej `language`,
`scopes` i `docs`. Przykład dla monorepo backend + frontend:

```yaml
base: main
language: pl                 # język kart i raportu

docs:                        # gdzie żyje gust zespołu; TLAR ocenia kod względem tych plików
  - CLAUDE.md
  - "**/CLAUDE.md"
  - ".claude/rules/**/*.md"
  - ".claude/skills/**/SKILL.md"
  - "docs/adr/**/*.md"       # nie dawaj tu nieaktualnych docs (np. archiwum planów)

scopes:
  backend:
    include: ["src/**", "tests/**"]
    exclude: ["src/**/generated/**"]
    docs: ["src/CLAUDE.md"]  # dodatkowe docs tylko dla tego scope'u
  frontend:
    include: ["frontend/**"]
default_scope: backend

tags:                        # stałe powody przy „nie lubię” (Claude dorzuca 2-3 pod kartę)
  - wrong layer
  - naming

reports:
  path: "docs/tlar/pr-{pr}/{sha}-{reviewer}.md"   # zmienne: {pr} {branch} {sha} {reviewer} {scope} {date}
  commit: true                                    # commit raportu na branch (nigdy push)
```

---

## 2. Codzienna praca

```bash
cd <repo>
git checkout <branch-z-PR-em>
tlar                          # default_scope, PR wykryty automatycznie
```

1. **Analiza** trwa 1–3 min (~$1 na PR średniej wielkości). Spinner pokazuje, co Claude czyta.
   Wynik jest cache'owany per diff: kolejne `tlar` na tych samych zmianach otwiera się od razu.
2. **Mapa**: kształt całej zmiany w kilku linijkach. `enter` → karty.
3. **Karty**: od najważniejszych. Oceniasz każdą albo kończysz wcześniej (`q`).
4. **Podsumowanie**: przegląd decyzji i powodów, `e` żeby poprawić powód, `w` żeby zapisać.
5. **Raport** ląduje w `docs/tlar/pr-<nr>/…md` i jest commitowany. Pushujesz sam.
6. Przekaż raport agentowi kodującemu:
   ```bash
   claude "Apply the fixes from docs/tlar/pr-42/a1b2c3d-jan.md (section 1)"
   ```

### Inne wywołania

```bash
tlar --scope frontend         # inny scope z .tlar.yaml
tlar --pr 42                  # dowolny PR bez checkoutu (raport zapisze się, ale nie zacommituje)
tlar --no-cache               # wymuś nową analizę
tlar -C ~/Repos/projekt       # uruchom dla innego katalogu
tlar analyze --pr 42 > deck.json   # sama talia jako JSON, bez UI
```

### Klawisze

| Klawisz | Akcja |
|---|---|
| `→` / `l` | lubię |
| `←` / `h` | nie lubię → wybór tagów (`1-9` / `space`), `enter`, opcjonalne zdanie, `enter` |
| `s` | ★ to ma być wzorzec |
| `↓` / `j` | pomiń (bez decyzji) |
| `↑` / `k` | więcej kontekstu: szerszy kod, wszystkie elementy, lista plików |
| `space` / `pgdn` / `pgup` / kółko myszy | przewijanie karty |
| `o` | otwórz „serce” karty w `$VISUAL` / `$EDITOR` (VS Code/Cursor: `-g plik:linia`) |
| `b` | poprzednia karta |
| `q` | zakończ → podsumowanie |
| `w` (w podsumowaniu) | zapisz raport i wyjdź |
| `ctrl+c` ×2 | wyjdź bez zapisu |

---

## 3. Jak czytać kartę

```
 NEW WORKER   SyncInvoicesWorker   RULE · DEVIATES   3/9 · p5
───────────────────────────────────────────────────────────────
Co to jest i jak pasuje do reszty.
Ocena: jak ma się do reguły/wzorca i dlaczego to ważne.

✓ skills/workers.md
    “Workery uruchamiamy przez kolejkę, nie przez cron”

Heart  backend/workers/sync_invoices.py:18-34
18 ▌ def perform(...):
19+▌     ...                 ← „+” = linia dodana w tym PR

Called from
→ backend/config/schedule.py:14  rejestracja w cronie
```

**Tryb oceny** (badge w nagłówku) mówi, względem czego karta jest oceniana:

| Badge | Znaczenie |
|---|---|
| `RULE · CONFORMS / DEVIATES` | jest spisana reguła w docs; karta ją cytuje |
| `PATTERN · CONFORMS / DEVIATES` | brak reguły, ale kod ma wyraźny wzorzec („11 z 12 workerów…”) |
| `NEW GROUND` | brak reguły i wzorca: Twoja decyzja ustala precedens |
| `DOCS ↔ CODE` | docs i kod mówią co innego |

**Dowody**: każda lokalizacja i cytat są sprawdzane względem przeglądanego commita.
`✓` = cytat znaleziony dosłownie, `?` = nie znaleziony, `⚠` = coś się nie zgadza (np. plik
nie istnieje). Nie ufaj karcie z ostrzeżeniami bez zajrzenia w kod (`o`).

### Co oznacza Twój swipe

Znaczenie decyzji zależy od trybu karty, i od tego zależy, gdzie trafi w raporcie:

| Karta | ← nie lubię | ★ |
|---|---|---|
| reguła, kod zgodny | **reguła jest zła** → „Reguły do zmiany” | — |
| reguła, kod niezgodny | poprawka w PR → „Poprawki” | odstępstwo jest lepsze → „Reguły do zmiany” |
| wzorzec / nowy teren | poprawka w PR + **brakująca reguła** | kandydat na regułę → „Brakujące reguły” |
| docs ↔ kod | poprawka w PR + „Sprzeczności” | „Sprzeczności” |

Zasada: wszystko, co lubisz albo nie lubisz, powinno w końcu być w docs. Jeśli dwie osoby
oceniają tę samą kartę różnie, to albo ktoś nie zna docs, albo reguły brakuje i trzeba ją spisać.

---

## 4. Raport

```
docs/tlar/pr-42/a1b2c3d-jan-kowalski.md
```

Frontmatter (PR, SHA, reviewer, decyzje z ID kart) + sekcje:

1. **Poprawki do PR-a**: dla agenta kodującego, z `plik:linia` i Twoim powodem
2. **Brakujące reguły**: decyzje, które powinny trafić do docs
3. **Reguły do zmiany**: nie zgadzasz się z istniejącą regułą
4. **Sprzeczności docs ↔ kod**
5. **Zaakceptowane**
6. **Pokrycie**: ile kart i jaki procent zmienionych linii przejrzałeś, czego nie

Commit raportu zawiera tylko plik raportu (inne zmiany w stage zostają nietknięte) i nigdy nie
jest pushowany automatycznie. Katalog raportów jest wykluczony z analizowanego diffa, więc
commit raportu nie unieważnia cache.

---

## 5. Gdy coś nie działa

| Objaw | Przyczyna / co zrobić |
|---|---|
| `no changes: … has nothing on top of origin/main` | branch nie ma commitów względem base; zrób `git fetch` albo sprawdź `base` w configu |
| `no changes in scope "backend"` | zmiany są poza `include` scope'u; użyj `--scope` albo popraw `.tlar.yaml` |
| `claude timed out` | duży PR; podnieś `timeout:` w `.tlar.yaml` (domyślnie `20m`) |
| `claude failed (…)` | sprawdź, czy `claude -p "hi"` działa w tym katalogu (logowanie, limity) |
| `report not committed: the reviewed branch is not checked out` | użyłeś `--pr N` bez checkoutu; raport jest zapisany, zacommituj go ręcznie albo usuń |
| ostrzeżenie o niezacommitowanych zmianach | review obejmuje tylko commity; zacommituj albo zignoruj |
| karta wygląda na złą / nieaktualną | `tlar --no-cache` wymusza nową analizę |

Cache talii: `~/Library/Caches/tlar/` (macOS) / `~/.cache/tlar/` (Linux). Można bezpiecznie
usunąć.

---

## 6. Prywatność

TLAR wysyła diff i pliki, które Claude Code zdecyduje się przeczytać w repozytorium, do Claude'a
przez Twoją instalację Claude Code, na warunkach Twojego konta. Nic poza tym nie opuszcza Twojej
maszyny. Claude działa tylko z narzędziami do odczytu (`Read`, `Grep`, `Glob`, odczytowe komendy
`git` i powłoki); narzędzia edycji są zablokowane.

---

## 7. Rozwój

```bash
make build            # bin/tlar
make test             # go vet + testy
```

Struktura:

```
cmd/tlar/            CLI: flagi, spinner, zapis i commit raportu
internal/config/     .tlar.yaml + domyślne
internal/gitx/       git/gh: target, diff, pathspecy scope'ów, commit
internal/analyze/    prompt, claude -p (stream-json + JSON Schema), weryfikacja dowodów, cache
internal/cards/      model talii = kontrakt z Claude (cards.Schema)
internal/session/    decyzje → sekcje raportu, render .md
internal/tui/        Bubble Tea v2: mapa, karty, tagi, podsumowanie
```

Zmiana promptu: `internal/analyze/prompt.go`; podbij `PromptVersion`, żeby unieważnić cache.

Test TUI na prawdziwej talii:

```bash
tlar analyze -C <repo-projektu> --pr 42 > /tmp/deck.json
TLAR_DECK=/tmp/deck.json TLAR_REPO=<repo-projektu> TLAR_SHOW=card1 go test ./internal/tui -run Smoke -v
# TLAR_SHOW: map | card1 | card1x | tags | note | summary | report
```
