# Szybki start (selfhost)

Ten przewodnik prowadzi od zera do działającej aplikacji dla Twojego domu. Homie to jeden program z wbudowanym interfejsem i bazą SQLite, więc nie potrzebujesz osobnego serwera bazy danych.

Co dostajesz: przepisy (także z importu), tygodniowy plan (kto gotuje i na ile porcji), listę zakupów, która odejmuje to, co masz w spiżarni, spiżarnię, meal prep z zamrażalką, wartości odżywcze oraz konta domowników i zaproszenia. Aplikacja działa w przeglądarce na telefonie i komputerze, po polsku albo po angielsku.

## Wymagania

- Ścieżka A (zalecana): Docker. Nie musisz instalować Go ani Node.
- Ścieżka B: Go 1.26, Node 22 i `make`.

Gotowy obraz w rejestrze jeszcze nie istnieje, dlatego obraz budujesz lokalnie z tego repozytorium. Pierwsze budowanie trwa kilka minut.

```bash
git clone https://github.com/MarcinCho/mealplan.git
cd mealplan
```

## Ścieżka A: Docker

```bash
docker build -t homie .
docker run -d --name homie --restart unless-stopped \
  -p 127.0.0.1:8080:8080 -v homie-data:/data \
  -e HOMIE_COOKIE_SECURE=false homie
```

- `-p 127.0.0.1:8080:8080` wystawia aplikację tylko na tym komputerze. Nie zmieniaj tego na `8080:8080`, dopóki nie skończysz pierwszej konfiguracji (zobacz niżej).
- `-v homie-data:/data` to nazwany wolumen z bazą. Bez niego dane znikną razem z kontenerem.
- `HOMIE_COOKIE_SECURE=false` jest potrzebne tylko do testu po zwykłym `http://localhost`. Przy HTTPS usuń je (patrz sekcja HTTPS).

Sprawdź, że działa: `curl -s localhost:8080/api/v1/auth/status` zwraca JSON z `setupRequired: true`, dopóki nie utworzysz konta.

## Ścieżka B: z kodu źródłowego

```bash
make build
HOMIE_COOKIE_SECURE=false ./bin/homie
```

`make build` najpierw buduje interfejs (`npm ci` i `npm run build` w `web/`), a potem binarkę `bin/homie`. Samo `go build` bez wcześniejszego zbudowania interfejsu daje pustą stronę. Możesz też użyć `make run`, które robi to samo.

Domyślnie baza to plik `mealplan.db` w katalogu, z którego uruchamiasz program (wraz z plikami `-wal` i `-shm`). Adres nasłuchu to `:8080`. Pełna lista zmiennych jest w [Tryby i konfiguracja](modes.md), np. `HOMIE_ADDR`, `HOMIE_DB_DSN`.

## Pierwsze uruchomienie

```mermaid
flowchart TD
    A[Otwórz http://localhost:8080] --> B[Formularz pierwszego uruchomienia]
    B --> C[Nazwa gospodarstwa i konto administratora]
    C --> D[Menu konta, Domownicy, Utwórz link]
    D --> E[Wyślij link domownikowi]
    E --> F[Domownik zakłada konto]
```

1. Otwórz `http://localhost:8080`. Zobaczysz formularz pierwszego uruchomienia.
2. Podaj nazwę gospodarstwa, login (3 do 64 znaków: małe litery, cyfry, `.`, `_`, `-`), nazwę wyświetlaną i hasło administratora. Hasło ma od 12 do 128 znaków.
3. Aby dodać rodzinę, wybierz Domownicy w nawigacji, a w sekcji Zaproszenia wybierz Utwórz link. Link jest ważny 72 godziny, jest jednorazowy i pokazuje się tylko raz, więc skopiuj go od razu.

Uwaga: dopóki nie ukończysz kroku 2, formularz może wypełnić każdy, kto ma dostęp do adresu. Nie wystawiaj portu publicznie przed jego zakończeniem.

## HTTPS i dostęp z telefonu (Tailscale)

Telefon potrzebuje HTTPS, a zaproszenia muszą być tworzone przez adres, który zadziała u odbiorcy (link budowany jest z adresu strony, więc link z `localhost` nie zadziała). Najprościej użyć Tailscale:

```bash
tailscale serve --bg 8080
```

Potem kontener musi działać z `HOMIE_COOKIE_SECURE=true` (domyślnie). Jeśli uruchomiłeś go z `-e HOMIE_COOKIE_SECURE=false`, utwórz go ponownie bez tej zmiennej. Dane są bezpieczne w wolumenie:

```bash
docker rm -f homie
docker run -d --name homie --restart unless-stopped \
  -p 127.0.0.1:8080:8080 -v homie-data:/data homie
```

Szczegóły (certyfikaty, udostępnianie maszyny domownikom) opisuje [Wdrożenie selfhost z Tailscale](deployment-selfhost.md).

## Homie jako aplikacja na telefonie

Strona instaluje się na ekranie początkowym jak aplikacja (PWA): z własną ikoną, bez paska adresu i z dolną nawigacją nad paskiem home iPhone'a. Najpierw ustaw dostęp przez HTTPS (sekcja wyżej), potem:

- **iPhone (Safari):** otwórz adres aplikacji Homie, stuknij Udostępnij, potem „Do ekranu początkowego” i Dodaj.
- **Android (Chrome):** otwórz adres, menu ⋮, potem „Zainstaluj aplikację” albo „Dodaj do ekranu głównego”.

Zainstalowana aplikacja ma osobną sesję od przeglądarki, więc za pierwszym razem zaloguj się ponownie. Do działania potrzebuje połączenia z serwerem, trybu offline nie ma. Ikony powstają z logo; jak je odtworzyć, opisuje `web/icons/README.md`.

## Docker Compose

W katalogu głównym repozytorium leży plik `docker-compose.yml` z tą samą konfiguracją (budowanie lokalne, wolumen `homie-data`, port tylko na `127.0.0.1`, `restart: unless-stopped`):

```bash
docker compose up -d --build
docker compose logs -f
docker compose down
```

`docker compose down` nie usuwa wolumenu z danymi (usunąłby go dopiero `down -v`). Do testu po HTTP w `docker-compose.yml` usuń `# ` z początku linii `# HOMIE_COOKIE_SECURE: "false"` (zachowaj wcięcie, linia leży pod `environment:`).

Przechodzisz ze starego wdrożenia Mealplana? Twoje dane są w wolumenie `mealplan-data`, a nowy wolumen nazywa się `homie-data`. Najprościej podmontować stary wolumen w nowym kontenerze (`-v mealplan-data:/data`) — plik bazy (`mealplan.db`) ma niezmienioną nazwę — albo skopiować pliki wg instrukcji z sekcji kopii zapasowej.

Polityka `restart: unless-stopped` (w `docker run`: `--restart unless-stopped`) uruchamia aplikację ponownie po restarcie komputera i po awarii, dopóki sam jej nie zatrzymasz.

## Dane, kopie zapasowe, aktualizacje, logi

Wszystkie dane to baza SQLite: `/data/mealplan.db` (plus `-wal` i `-shm`, jeśli istnieją) w wolumenie `homie-data`.

Kopia zapasowa (zatrzymaj kontener, skopiuj pliki, uruchom ponownie):

```bash
docker stop homie
docker run --rm -v homie-data:/data -v "$PWD":/backup busybox sh -c 'cp /data/mealplan.db* /backup/'
docker start homie
```

Kopiowanie działającej bazy nie jest bezpieczne, bo plik `-wal` może zawierać zmiany jeszcze nieprzeniesione do głównego pliku. Aby przywrócić dane, zatrzymaj kontener i skopiuj pliki z powrotem do `/data` (właścicielem ma być uid 65532).

Aktualizacja: pobierz nowe zmiany, zbuduj obraz i utwórz kontener ponownie. Migracje bazy uruchamiają się automatycznie przy starcie. Wolumen zostaje.

```bash
git pull
docker build -t homie .
docker rm -f homie
docker run -d --name homie --restart unless-stopped \
  -p 127.0.0.1:8080:8080 -v homie-data:/data homie
```

Przed aktualizacją zrób kopię zapasową. Z Compose: `git pull && docker compose up -d --build`.

Logi: `docker logs -f homie` (albo `docker compose logs -f`). Program loguje na stderr, a przy starcie zapisuje linię `listening` z adresem i trybem.

## Rozwiązywanie problemów

| Objaw | Przyczyna i rozwiązanie |
|---|---|
| Pusta strona po zwykłym `go build` | Interfejs nie został zbudowany. Użyj `make build` albo Dockera. |
| `unable to open database file` przy montowaniu katalogu z hosta | Obraz działa jako uid 65532. Wykonaj `sudo chown 65532:65532 ./data` albo użyj wolumenu nazwanego. |
| Logowanie się udaje, ale po chwili wracasz do ekranu logowania | Ciastko `Secure` nie jest wysyłane przez zwykłe HTTP. Do testu lokalnego ustaw `HOMIE_COOKIE_SECURE=false`, a na stałe użyj HTTPS. |
| Po włączeniu HTTPS logowanie nie działa | Kontener wciąż ma `HOMIE_COOKIE_SECURE=false`. Utwórz go ponownie bez tej zmiennej. |
| `port is already allocated` lub `address already in use` | Port 8080 jest zajęty. Zmień lewą stronę mapowania, np. `-p 127.0.0.1:8090:8080`. |
| Zapomniane hasło administratora | W tej wersji nie ma resetu hasła (ani w interfejsie, ani w API). Zapisz hasło administratora w menedżerze haseł i rób kopie zapasowe. W ostateczności zostaje założenie nowego gospodarstwa na pustym wolumenie, co oznacza utratę danych z obecnego. |
| Zbyt wiele nieudanych logowań | Blokada działa na login i adres IP i wygasa po najwyżej 15 minutach (zobacz [Bezpieczeństwo](security.md)). |

## Co dalej

- **Język:** przełącznik „Język / Language” jest pod formularzem logowania i na stronie Konto. Wybór zapamiętuje przeglądarka, domyślnie jest polski.
- **Przepisy:** dodaj je w zakładce Przepisy, ręcznie albo przez Importuj (link lub wklejony tekst). Jeśli używasz Claude, pobierz tam umiejętność SKILL.md ([Import przepisów](import.md)).
- **Plan:** zaplanuj tydzień w zakładce Plan. Wybierz, kto gotuje które danie i na ile porcji. Domyślną liczbę porcji na posiłek ustawisz w Ustawieniach gospodarstwa (menu konta).
- **Spiżarnia:** wpisz, co masz w domu. Lista zakupów to odejmie ([Spiżarnia](pantry.md)).
- **Zakupy:** wygeneruj listę w zakładce Zakupy, a po zakupach przenieś odhaczone pozycje do spiżarni.
- **Meal prep:** jeśli gotujesz kilka dań naraz, zaplanuj sesję w zakładce Meal prep ([Meal prep](mealprep.md)).
- **Kalorie:** włącz śledzenie i ustaw dzienny cel na stronie Konto ([Wartości odżywcze](nutrition.md)).
- **Asystent produktów (opcjonalnie):** administrator wkleja klucz OpenRouter w menu konta → Ustawienia gospodarstwa → „Asystent produktów (OpenRouter)” i klika „Sprawdź połączenie”. Klucz utworzysz na openrouter.ai w Settings → Keys. Bez klucza aplikacja działa normalnie.
- **Ustawienia gospodarstwa:** nazwa gospodarstwa (zmienia administrator), porcje na posiłek i asystent produktów.
- **Domownicy:** zaproś resztę rodziny.
