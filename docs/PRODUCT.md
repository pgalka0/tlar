# TLAR — Tinder Like Agent Reviewer

> Kilka minut w terminalu po każdym PR-ze, żeby sprawdzić, czy architektura idzie w dobrą stronę.

## 1. Problem

Kod pisze agent kodujący, a PR sprawdza agent reviewujący. Agent reviewujący wyłapuje błędy poprawności, ale nie wie, czy zmiana jest zgodna z gustem architektonicznym zespołu. Człowiek, żeby to ocenić, musi dziś przejrzeć cały PR w GitHubie, plik po pliku. To trwa długo, a najważniejsze decyzje giną w szumie.

## 2. Rozwiązanie

TLAR to CLI uruchamiane na branchu z otwartym PR-em. Analizuje diff, wyciąga z niego **koncepty** (nowy worker, serwis, repozytorium, zależność między modułami, kontrakt), ocenia każdy względem **dokumentacji zespołu** i pokazuje je jako talię kart. Każdą kartę oceniasz przesunięciem w lewo lub w prawo. Na końcu dostajesz raport `.md`, który przekazujesz agentowi kodującemu do poprawek.

## 3. Dla kogo

Zespół, który:
- pracuje z agentami kodującymi i reviewującymi,
- ma dobrze udokumentowany kod (CLAUDE.md, skille, docs architektoniczne),
- chce, żeby gust architektoniczny żył w dokumentacji, a nie w głowach.

## 4. Zasady produktowe

1. **Dokumentacja jest jedynym źródłem prawdy o guście.** Wszystko, co zespół uważa za dobre lub złe, ma być zapisane w docs. TLAR ocenia kod względem docs i wskazuje miejsca, w których docs brakuje.
2. **Jednostką przeglądu jest koncept, a nie plik.** Karta opisuje coś, co ma sens architektoniczny, a nie zbiór zmienionych linii.
3. **Każde twierdzenie ma dowód.** Karta cytuje kod (`file:line`) i źródło oceny (konkretny plik docs albo pliki, z których wyprowadzono wzorzec). CLI weryfikuje dowody deterministycznie.
4. **Pokrycie jest jawne.** Sesję można przerwać w każdej chwili, a TLAR zawsze mówi, jaka część zmian została przejrzana, a jaka nie.
5. **Najpierw koncepty, potem niuanse językowe.** Produkt działa dla większości języków od pierwszego dnia; specyfika języka to rozszerzenie.

## 5. Przebieg sesji

```
$ tlar                     # albo: tlar --scope backend
  1. wykrycie brancha, PR-a (gh) i base
  2. diff ograniczony do scope z configu
  3. analiza przez Claude (headless) → karty
  4. weryfikacja dowodów
  5. TUI: karta-mapa → karty konceptów (od najważniejszych)
  6. podsumowanie: przegląd dislike'ów, uzupełnienie powodów
  7. zapis raportu .md
```

## 6. Karty

### 6.1 Rodzaje kart

- **Karta-mapa** otwiera sesję i pokazuje kształt zmian, np. „3 nowe repozytoria: 2 per encja, trzecie (X) łączy dwie encje. 1 nowy worker. Nowa zależność `billing → users`”.
- **Karta konceptu** to pojedyncza zmiana architektoniczna.
- **Karta zbiorcza** łączy kilka podobnych konceptów (np. 6 analogicznych endpointów) i można ją rozwinąć.

### 6.2 Tryby oceny (ustalane per karta, nie per repozytorium)

| Tryb | Kiedy | Co pokazuje karta |
|---|---|---|
| **Reguła** | docs zawierają regułę dotyczącą konceptu | zgodność lub odstępstwo + cytat reguły ze ścieżką |
| **Wzorzec wyprowadzony** | brak reguły, ale kod ma wyraźny wzorzec | „11 z 12 workerów robi X, ten robi Y” + niższa pewność |
| **Nowy teren** | brak reguły i brak wzorca | „Pierwszy taki koncept, decyzja ustala precedens” |
| **Sprzeczność** | docs i kod mówią co innego | cytat docs + przykłady z kodu |

Tryb oceny jest ustalany osobno dla każdej karty, a nie dla całego repozytorium, bo poziom udokumentowania różni się między obszarami kodu.

### 6.3 Anatomia karty konceptu

```
┌─ [NOWY WORKER] SyncInvoicesWorker ──────── 3/14 ─ tryb: Reguła ─┐
│ Worker co 5 min pobiera faktury z API X i zapisuje przez        │
│ InvoiceRepo.                                                    │
│ ⚠ Odstępstwo: skills/workers.md §1 „Workery uruchamiamy przez   │
│   kolejkę, nie przez cron”                                      │
├─ Serce ─────────────────────────────────────────────────────────┤
│  backend/workers/sync_invoices.py:18-34                         │
│  def perform(...): ...                                          │
├─ Wywoływany z ──────────────────────────────────────────────────┤
│  backend/config/schedule.py:14                                  │
├─────────────────────────────────────────────────────────────────┤
│ ← nie lubię   → lubię   ↑ więcej   ★ wzorzec   o edytor   q     │
└─────────────────────────────────────────────────────────────────┘
```

## 7. Interakcje

| Klawisz | Akcja |
|---|---|
| `→` | lubię |
| `←` | nie lubię → od razu wybór tagów + opcjonalne jedno zdanie |
| `↑` | więcej kontekstu (pełniejszy kod, więcej miejsc wywołań) |
| `★` | to ma być wzorzec (kandydat na regułę w docs) |
| `o` | otwórz plik w `$EDITOR` |
| `q` | zakończ sesję (z raportem pokrycia) |

**Tagi przy dislike:** stała lista z configu plus 2–3 tagi zaproponowane przez Claude'a pod konkretną kartę.

### Znaczenie oceny zależy od trybu karty

| Tryb karty | ← nie lubię oznacza | ★ oznacza |
|---|---|---|
| Reguła, kod zgodny | **reguła jest zła**: do zmiany w docs | — |
| Reguła, kod niezgodny | poprawka w PR | reguła jest zła: odstępstwo jest lepsze |
| Wzorzec wyprowadzony / Nowy teren | poprawka w PR + **brakująca reguła** | kandydat na nową regułę |
| Sprzeczność | wskazanie, która strona jest błędna | — |

## 8. Priorytetyzacja kart

Liczba kart nie jest ograniczona. Kolejność:
1. Odstępstwa od reguł w docs i sprzeczności docs ↔ kod
2. Nowy teren i odstępstwa od wzorców wyprowadzonych
3. Nowe abstrakcje, warstwy, zależności, krawędzie między modułami
4. Zmiany kontraktów: publiczne API, schemat, migracje
5. Koncepty zgodne z regułami (zwykle zgrupowane w karty zbiorcze)

## 9. Raport

Raporty są grupowane **per PR**. Każda sesja to osobny plik, powiązany z commitem, na którym uruchomiono TLAR. Domyślna ścieżka (konfigurowalna, patrz §11):

```
docs/tlar/pr-<numer>/<sha-krótki>-<reviewer>.md
```

Gdy branch nie ma jeszcze PR-a, zamiast `pr-<numer>` używana jest nazwa brancha.

Format jest czytelny dla człowieka i dla agenta, a frontmatter (PR, branch, base, SHA, reviewer, scope, data, stabilne ID kart) pozwala w przyszłości porównywać sesje.

### Commitowanie raportów

- Domyślnie **włączone** (`reports.commit: true`).
- TLAR tworzy osobny commit zawierający **wyłącznie** plik raportu, np. `tlar: review PR #123 @ a1b2c3d (backend)`.
- TLAR **nigdy nie robi push**: decyzja o wypchnięciu należy do człowieka.
- Katalog raportów jest zawsze automatycznie wykluczony z diffa analizowanego przez TLAR, a commity raportów nie unieważniają cache (§12).
- Gdy w working tree są niezacommitowane zmiany, TLAR commituje tylko plik raportu (nie dotyka innych zmian w stage).

Sekcje:
1. **Poprawki do PR-a**: dla agenta kodującego, z odwołaniami `file:line` i powodem
2. **Brakujące reguły**: karty z trybów Wzorzec / Nowy teren, które dostały ocenę
3. **Reguły do zmiany**: dislike przy kodzie zgodnym z docs, ★ przy odstępstwie
4. **Sprzeczności docs ↔ kod**
5. **Pokrycie**: przejrzane karty, procent zmienionych linii, co pominięto

## 10. Praca zespołowa

Docs są jedynym źródłem prawdy, więc różne oceny tej samej karty przez dwie osoby oznaczają jedno z dwojga:
- **karta ma regułę**: ktoś nie zna docs, więc TLAR pokazuje regułę,
- **karta nie ma reguły**: brakuje reguły i te osoby powinny ją razem spisać.

W MVP każda osoba ma własny raport. Porównywanie raportów (`tlar compare`) jest poza MVP, ale format raportu je przewiduje.

## 11. Konfiguracja: `.tlar.yaml`

Plik w root repozytorium, ładowany przy każdym starcie.

```yaml
base: main

# źródła wiedzy o guście zespołu (globalne)
docs:
  - CLAUDE.md
  - .claude/skills/**
  - docs/architecture/**

# obszary przeglądu, np. monorepo z frontendem i backendem
scopes:
  backend:
    include: ["backend/**"]
    exclude: ["backend/**/tests/**", "backend/**/migrations/versions/**"]
    docs: ["backend/CLAUDE.md", "backend/docs/**"]   # dodatkowe docs scope'u
  frontend:
    include: ["frontend/**"]

default_scope: backend

# stałe tagi przy dislike
tags:
  - zła warstwa
  - za dużo odpowiedzialności
  - duplikuje istniejące
  - naming
  - niespójne z resztą kodu

reports:
  # szablon ścieżki raportu; dostępne zmienne:
  # {pr} numer PR-a (lub nazwa brancha, gdy PR nie istnieje), {branch},
  # {sha} krótki SHA, {reviewer} git user.name (slug), {scope}, {date}
  path: "docs/tlar/pr-{pr}/{sha}-{reviewer}.md"
  commit: true        # domyślnie true; false = tylko zapis pliku
```

Uruchamianie: `tlar` używa `default_scope`, a `tlar --scope frontend` nadpisuje scope.

## 12. Architektura (poziom produktowy)

- **CLI w Go**: jedna binarka, łatwa instalacja w zespole.
- **Analiza przez `claude -p`** (headless, wynik JSON). Claude korzysta z własnych narzędzi (Grep/Read), żeby znaleźć miejsca wywołań, więc działa w każdym języku bez kodu specyficznego dla języka.
- **Weryfikacja dowodów w Go**: każdy `file:line` i każdy snippet z karty musi istnieć w repozytorium. Karty z błędnymi dowodami są odrzucane albo oznaczane.
- **Cache kart** w katalogu cache użytkownika (`~/Library/Caches/tlar/` na macOS, `~/.cache/tlar/` na Linuksie), poza repozytorium. Kluczem jest hash analizowanego diffa (po zastosowaniu scope'u i wykluczeniu katalogu raportów) oraz konfiguracji. Dzięki temu commit z raportem nie unieważnia cache, a ponowne uruchomienie dla tych samych zmian startuje od razu.
- **TUI**: Bubble Tea.

## 13. Zakres MVP

**W MVP:**
- `.tlar.yaml` ze scope'ami, docs i tagami
- generowanie kart lokalnie przy uruchomieniu CLI
- karta-mapa, karty konceptów, karty zbiorcze
- cztery tryby oceny z cytowaniem źródeł
- swipe, tagi, ★, „więcej”, otwarcie w edytorze
- weryfikacja dowodów i cache
- raport `.md` z pokryciem, per PR, z konfigurowalną ścieżką
- automatyczny commit raportu (domyślnie włączony, bez push)

**Poza MVP (świadomie):**
- generowanie kart w CI / w tle
- komentarze w PR-ach
- `tlar fix` (automatyczne przekazanie raportu agentowi)
- `tlar compare` (porównanie sesji członków zespołu)
- automatyczne propozycje diffów do docs/skilli
- LSP / tree-sitter dla precyzyjniejszej analizy

## 14. Miary sukcesu

- Czas sesji: cel to kilka minut dla typowego PR-a.
- Te same tagi dislike pojawiają się rzadziej w kolejnych PR-ach.
- Rośnie udział kart w trybie **Reguła** względem **Nowy teren** (docs pokrywają coraz więcej).
- Liczba sprzeczności docs ↔ kod spada.

## 15. Ryzyka

| Ryzyko | Mitygacja |
|---|---|
| Ocena opiera się na streszczeniu Claude'a, a nie na kodzie | dowody na każdej karcie, deterministyczna weryfikacja |
| Fałszywe poczucie bezpieczeństwa | jawne pokrycie w trakcie i na końcu sesji |
| Zbyt wiele kart w dużym PR-ze | priorytetyzacja + karty zbiorcze; kalibracja w miarę użycia |
| Czas generowania kart | cache po SHA; generowanie w tle w kolejnych wersjach |
| Źle sklasyfikowane koncepty | feedback „↑ więcej” i iteracja promptu na realnych PR-ach |

## 16. Otwarte pytania

- Jak nazwać i wersjonować taksonomię konceptów (czy zespół może ją rozszerzać w configu)?
- Czy scope może mieć własne tagi?
