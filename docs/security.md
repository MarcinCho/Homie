# Bezpieczeństwo

## Zabezpieczenia

| Obszar | Rozwiązanie |
|---|---|
| Hasła | argon2id (m=64 MiB, t=3, p=2), 12 do 128 znaków, ograniczenie długości przed hashowaniem |
| Sesje | token 256 bit, w bazie tylko hash SHA-256; wygasanie po bezczynności (domyślnie 7 dni) i limit bezwzględny (domyślnie 30 dni) |
| Ciastka | sesyjne: `HttpOnly`, `Secure` (konfigurowalne), `SameSite=Lax`; ciastko CSRF ma te same `Secure` i `SameSite`, ale bez `HttpOnly`, bo czyta je frontend |
| CSRF | double-submit: ciastko `homie_csrf` + nagłówek `X-CSRF-Token` zgodne ze sobą i z tokenem sesji (porównanie w stałym czasie) |
| Trasy publiczne | tylko `Content-Type: application/json`, co blokuje formularze z innych witryn |
| Logowanie | limit na login (blokada od 5. kolejnej porażki) i na IP (od 30.), blokada 1 s podwajana do 15 min; identyczny błąd dla złego loginu i hasła; hashowanie atrapy dla nieistniejącego loginu wyrównuje czas odpowiedzi |
| Zaproszenia | jednorazowe, ważne 72 godziny (stała w `cmd/homie/main.go`, nie zmienna środowiskowa), token hashowany, zużycie atomowe w transakcji |
| Izolacja gospodarstw | `household_id` w zapytaniach, testy między dwoma gospodarstwami; obejmuje przepisy, plan i listę zakupów (obcy zasób zwraca `404 not_found`); wpis planu może wskazać tylko przepis i kucharza z własnego gospodarstwa |
| Integralność | włączone klucze obce (`foreign_keys`) w SQLite; przepis użyty w planie nie da się usunąć (`ON DELETE RESTRICT`, `409 in_use`) |
| Walidacja wejścia | `sourceUrl` tylko `http` lub `https` z hostem (odrzucone `javascript:`, `data:`); limity długości nazw, liczby składników, ilości i porcji |
| Członkowie | usunięcie członka kasuje jego sesje w gospodarstwie i czyści go z roli kucharza; ostatniego administratora nie można zdegradować ani usunąć (`409 last_admin`, blokada administratorów w transakcji) |
| Samodzielne usuwanie konta | `DELETE /api/v1/auth/account` wymaga obecnego hasła (`403 invalid_credentials`) i przechodzi przez tę samą ścieżkę co usunięcie członka (blokada ostatniego administratora `409 last_admin`, czyszczenie `cook_user_id`/`assignee_id` i sesji); wiersz `app_user` jest trwale usuwany, dokumenty i dane modułów zostają przy gospodarstwie (`created_by` ustawia się na `NULL`), a ciasteczka sesji wygasają |
| Nagłówki | CSP, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `X-Frame-Options: DENY`, HSTS przy `Secure`, `Cache-Control: no-store` dla `/api/` |
| Audyt | tabela `audit_event` (zdarzenia `setup`, `login`, `login_failed`, `invite_created`, `invite_revoked`, `invite_accepted`, `role_changed`, `member_removed`, `secret_changed`, `key_rotated`, `backup_created`, `backup_failed`, `document_opened`, `document_downloaded`, `register_requested`, `register_completed`, `password_changed`, `reset_requested`, `reset_completed`, `password_reset_by_operator`, `household_disabled`, `household_enabled`, `email_send_failed`) |
| Rejestracja i resety | anty-enumeracja na `register` i `forgot` (zawsze `202`; przy istniejącym koncie na `register` cichy alert e-mail do właściciela); tokeny 256-bitowe hashowane SHA-256 i jednorazowe (rejestracja 24 h, reset 1 h); `reset` i CLI `users reset-password` kasują wszystkie sesje użytkownika; samodzielna zmiana hasła (`POST /api/v1/auth/password`) wymaga obecnego hasła (`403 invalid_credentials`) i zachowuje aktywne sesje |
| Wyłączone gospodarstwa | kolumna `household.disabled` sprawdzana w ścieżce uwierzytelniania sesji (ten sam odczyt `HouseholdByID`, bez dodatkowego zapytania); wyłączone gospodarstwo blokuje wszystkie trasy prywatne (`403 household_disabled`) bez usuwania danych |

## Import z adresu URL (SSRF)

Import przepisu z linku sprawia, że serwer łączy się z adresem podanym przez użytkownika. Szczegóły działania: [import.md](import.md).

| Obszar | Rozwiązanie |
|---|---|
| Blokowane zakresy | loopback (`127.0.0.0/8`, `::1`), prywatne (`10/8`, `172.16/12`, `192.168/16`, `fc00::/7`), link-local (`169.254/16`, `fe80::/10`), multicast, adres nieokreślony, `0.0.0.0/8`, `100.64.0.0/10` (CGNAT i adresy tailnetu Tailscale), `198.18.0.0/15` (testy wydajności), `240.0.0.0/4` (zarezerwowane, w tym `255.255.255.255`), `192.0.0.0/24` (protokoły IETF) oraz zakresy IPv6 osadzające IPv4 lub przestarzałe: `64:ff9b::/96` i `64:ff9b:1::/48` (NAT64), `2002::/16` (6to4), `::/96` (zgodne z IPv4), `fec0::/10` (site-local) i `2001::/32` (Teredo); adresy IPv4 zapisane jako IPv6 (`::ffff:a.b.c.d`) są sprawdzane jako IPv4 |
| Moment kontroli | w dialerze (`net.Dialer.Control`), po rozwiązaniu DNS i tuż przed połączeniem z konkretnym IP; dzięki temu zabezpieczone są też każde przekierowanie i rebinding DNS (nazwa rozwiązująca się najpierw na adres publiczny, potem na prywatny) |
| Przekierowania | najwyżej 5; przekierowanie na nie-`http(s)`, adres z danymi logowania lub inny port niż 80/443 kończy się błędem |
| Schematy i porty | tylko `http` i `https`, porty 80 i 443, bez `user:pass@` |
| Proxy | brak: proxy z zmiennych środowiskowych (`HTTP_PROXY` itd.) jest wyłączone, żeby nie obejść kontroli adresów |
| Limity pobierania | 2 MB treści, 10 s na całe żądanie, tylko typy HTML; połączenia bez keep-alive |
| Limit częstotliwości | 10 importów z linku na minutę na użytkownika (`429 rate_limited`), żeby serwer nie służył do skanowania sieci; licznik jest w pamięci procesu, jak limiter logowania |
| Treść błędów | odpowiedź zawiera tylko kod (`import_blocked`, `import_failed`, `import_timeout`); przyczyna błędu sieci jest odrzucana, bo komunikat z dialera zdradzałby, które wewnętrzne hosty istnieją |
| Wynik | szkic to dane: tekst jest zawsze escapowany przy wyświetlaniu (interpolacja Vue, bez `v-html`), a surowy HTML pobranej strony nigdy nie jest renderowany; `sourceUrl` przechodzi tę samą walidację `http`/`https` co zwykły przepis |
| Brak zapisu | endpointy importu niczego nie zapisują; przepis powstaje dopiero z zatwierdzonego podglądu |

## Sekrety i sejf

Sekrety gospodarstwa (klucz OpenRouter) i treść plików dokumentów są szyfrowane w spoczynku schematem koperty **KEK/DEK**:

| Element | Co to jest | Gdzie leży |
|---|---|---|
| **KEK** (master key) | losowe 32 bajty, klucz szyfrujący klucze | poza bazą: `HOMIE_MASTER_KEY` (base64) albo `HOMIE_MASTER_KEY_FILE`, awaryjnie plik `homie.key` (0600) obok pliku bazy |
| **DEK** | losowe 32 bajty per gospodarstwo, szyfruje dane i sekrety | w bazie wyłącznie **zawinięty** KEK-iem (tabela `household_key`, tworzony leniwie) |
| **Sekret** | wartość `enc:v2:` (base64: nonce + AES-256-GCM) | kolumna w tabeli `household` |
| **Plik dokumentu** | szyfrogram nonce + AES-256-GCM pod katalogiem plików | `FilesDir`/`documents/` (opis: [Dokumenty](#dokumenty-sejf)) |

Zasady:

- **Szyfrowanie jest zawsze włączone** (secure by default): gdy brak `HOMIE_MASTER_KEY` i `HOMIE_MASTER_KEY_FILE`, pierwsze uruchomienie generuje `homie.key` obok pliku bazy (uprawnienia 0600) i ostrzega w logu startowym. Wygenerowany plik trzymaj potem jak sekret: przenieś go poza wolumen danych (ustaw `HOMIE_MASTER_KEY_FILE`) i zapisz osobno w menedżerze haseł — **utraty klucza nie da się odwrócić**: dane pozostają zaszyfrowane na zawsze.
- **Nonce** każdej operacji to 96 bitów z `crypto/rand`; noncey chunków kopii zapasowej łączą losowy prefiks archiwum z licznikiem chunków. Klucze i sekrety nie trafiają do logów ani komunikatów błędów.
- **Stare formaty** są czytane przejrzyście: jawny tekst i `enc:v1:` (poprzedni, globalny klucz z `HOMIE_SECRET_KEY`) są przy pierwszym odczycie podnoszone do `enc:v2:` bez udziału użytkownika. `HOMIE_SECRET_KEY` służy **wyłącznie do odczytu starych blobów** — nowe zapisy zawsze idą przez sejf; po podniesieniu do `enc:v2:` stary klucz nie jest już potrzebny i można go usunąć. Narzędzie do czytania starych blobów nie ładuje ich ponownie jawnym tekstem (szczegóły: [Tryby i konfiguracja](modes.md)).
- **Rotacja KEK-a**: `homie keys rotate --new-key base64 | --new-key-file plik` przepakowuje (rewrap) wszystkie DEK-i w jednej transakcji — zaszyfrowane dane się nie zmieniają, a stary KEK od razu przestaje działać. Zatrzymaj serwer na czas rotacji (proces trzyma stary KEK w pamięci) i uruchom go z nowym kluczem. **Poprzedni klucz zachowaj chwilę**: kopie zapasowe zrobione przed rotacją nadal go potrzebują.
- **Kopie zapasowe**: klucz do archiwum jest wyprowadzany z KEK-a przez HKDF-SHA256 (etykieta `homie-backup-v1`) — inny niż KEK (separacja domen), więc można go podać przy odtwarzaniu bez ujawniania KEK-a. Format archiwum opisany przy `homie backup` niżej.

## Dokumenty (Sejf)

Treść pliku dokumentu jest szyfrowana DEK-iem gospodarstwa (AES-256-GCM, schemat koperty z sekcji [Sekrety i sejf](#sekrety-i-sejf)) i zapisywana pod katalogiem plików (`files/documents/<losowy identyfikator>.bin`, uprawnienia 0600). W bazie zostają wyłącznie metadane; **nazwa oryginalna pliku nigdy nie trafia na dysk** — służy tylko do wyświetlenia (i do nagłówka `Content-Disposition` przy pobieraniu).

| Obszar | Rozwiązanie |
|---|---|
| Typ pliku | rozpoznawany wyłącznie po treści (`http.DetectContentType` na pierwszych 512 bajtach); deklaracja MIME klienta jest ignorowana; dozwolone wyłącznie PDF, JPEG i PNG (`415 unsupported_type`) |
| EXIF/GPS | obrazy (JPEG, PNG) są dekodowane i zapisywane od nowa standardową biblioteką — metadane z aparatu (w tym lokalizacja GPS) nie przechodzą; dekodowanie ma limit pikseli (bomba dekompresji: małe archiwum mogłoby rozpakować się do gigabajtów pamięci) |
| PDF | przechodzi bez zmian, więc **metadane PDF (autor, oprogramowanie) zostają** — świadome ograniczenie, patrz [Model zagrożeń](threat-model.md); punktami łagodzącymi są audyt dostępu i pobieranie zawsze jako załącznik |
| Download | zawsze `Content-Disposition: attachment` z bezpiecznie zakodowaną nazwą (`mime.FormatMediaType`, RFC 2231), `Content-Type` zapisany po węchu, `Cache-Control: no-store`, `X-Content-Type-Options: nosniff` — plik nie otworzy się w przeglądarce w kontekście aplikacji |
| Uprawnienia | dokument `sensitive` widzi i może usunąć wyłącznie administrator; dla członka zachowuje się jak nieistniejący (`404`, nie `403` — nie ujawniamy jego istnienia); oznaczenie `sensitive` zmienia tylko administrator (`403`) |
| Izolacja | każde zapytanie niesie `household_id` z sesji; pliki są szyfrowane DEK-iem konkretnego gospodarstwa, więc nawet pomyłka ścieżki nie ujawni treści innemu gospodarstwu (tag GCM) |
| Ścieżki | klucz storage (`documents/<32 znaki hex>.bin`) generuje serwer z `crypto/rand`; dane wejściowe nigdy nie stają się ścieżką na dysku |
| Audyt | `document_opened` (szczegóły) i `document_downloaded` (pobranie pliku) z gospodarstwem, użytkownikiem i identyfikatorem dokumentu; lista nie zapisuje zdarzeń |
| Limity | 25 MB na plik (`http.MaxBytesReader` na całym ciele żądania plus kontrola w domenie) oraz opcjonalna quota bajtów per gospodarstwo (`HOMIE_FILES_QUOTA_BYTES`): przekroczenie zwraca `413 quota_exceeded` (`usedBytes`, `quotaBytes`) przed zapisem pliku na dysk (brak sierot); `DELETE` dokumentu naturalnie zwalnia miejsce |

## Kopie zapasowe (`homie backup` / `homie restore`)

`homie backup --out plik.homiebak` tworzy szyfrowane archiwum: spójna kopia bazy SQLite (`VACUUM INTO`, działa także przy działającym serwerze) plus katalog plików (`files/` obok bazy; gdy go jeszcze nie ma — sama baza). Tar jest szyfrowany AES-256-GCM chunkami po 8 MiB. Nagłówek archiwum niesie: magic `HOMIEBAK`, wersję formatu, losowy prefiks nonce, liczbę chunków, rozmiar i SHA-256 tekstu jawnego; każdy chunk uwierzytelnia nagłówek (AAD), a odtwarzanie weryfikuje całość przed wypakowaniem — zmieniony bajt albo zły klucz przerywają `homie restore`.

`homie restore plik.homiebak --out katalog` weryfikuje integralność i rozpakowuje do wskazanego katalogu; **sam nigdy nie nadpisuje katalogu danych**. Postgres nie jest (jeszcze) wspierany — `homie backup` zwraca wtedy `not supported yet`; dla Postgresa użyj `pg_dump`.

Procedura krok po kroku (selfhost i Docker): [Szybki start](quickstart.md#kopia-zapasowa-i-odtwarzanie).

## Asystent produktów (OpenRouter)

| Obszar | Rozwiązanie |
|---|---|
| Klucz | opcjonalny klucz OpenRouter gospodarstwa jest szyfrowany DEK-iem gospodarstwa (`enc:v2:`) — zobacz [Sekrety i sejf](#sekrety-i-sejf). Kopie zapasowe bazy zawierają go w tej samej postaci (archiwum jest dodatkowo szyfrowane całościowo), więc traktuj je jak sekret |
| Dostęp | API nigdy nie zwraca klucza, tylko `keyHint` (ostatnie 4 znaki); ustawić i usunąć go może tylko administrator; zmiana zapisuje zdarzenie audytu `secret_changed` |
| Dane wysyłane | do OpenRoutera trafiają nazwy składników z ilością i jednostką, nazwy produktów i aliasy oraz (przy szukaniu duplikatów) wartości na 100 g. Nie są wysyłane: hasła, loginy, plan, dziennik jedzenia, spiżarnia ani adresy e-mail |
| Model | domyślnie `google/gemini-3.1-flash-lite` (`DefaultModel` w `internal/assistant/openrouter.go`); administrator zmienia go w ustawieniach |
| Limit | endpointy modelu dzielą limit importu: 10 zapytań na minutę na użytkownika (`429 rate_limited`) |
| Błędy | odpowiedź niesie kod (`assistant_bad_key`, `assistant_no_credit`, `assistant_bad_model`, `assistant_unavailable`) i oczyszczony komunikat (status oraz skrócony opis błędu OpenRoutera, bez klucza); klucz nie trafia do logów ani komunikatów |
| Skutki | model niczego nie zapisuje ani nie scala: propozycje są danymi, a zmiana następuje po zatwierdzeniu przez użytkownika |

## Znane ograniczenia

- **Metadane PDF nie są usuwane.** PDF zapisujemy bez zmian (nie dekodujemy go do ponownego zapisu, jak obrazy), więc pola dokumentu PDF (autor, oprogramowanie, ewentualne znaczniki) zostają. Punkty łagodzące: audyt dostępu i pobieranie zawsze jako załącznik. Szczegóły: [Dokumenty](#dokumenty-sejf) i [Model zagrożeń](threat-model.md).
- **CSP dla stylów** dopuszcza `unsafe-inline`, bo Vuetify wstrzykuje arkusz motywu w czasie działania. Skrypty mają ścisłe `script-src 'self'`. Analiza i plan naprawy (nonce): [Model zagrożeń](threat-model.md).
- **Limiter prób jest w pamięci procesu.** Przy jednej instancji (`selfhost`) wystarcza. W trybie `hosted` z wieloma instancjami trzeba go przenieść do bazy (Etap 5). Restart procesu zeruje liczniki.
- **Klucz serwera to nie zero-knowledge.** Posiadacz KEK-a (i danej gospodarstwa) może odczytać sekrety; operator hostingu w przyszłym trybie `hosted` widzi KEK-a podanego przez środowisko. Ścieżka przejścia (KEK z hasła administratora) jest zaprojektowana w warstwie koperty: [Model zagrożeń](threat-model.md).
- **Backup Postgresa** nie jest wspierany (`not supported yet`); dla Postgresa pozostaje `pg_dump`.
- **Adres IP klienta** to `RemoteAddr`. Za reverse proxy (np. `tailscale serve`) wszystkie żądania mają ten sam klucz IP. W Dockerze z `-p 127.0.0.1:8080:8080` `RemoteAddr` to adres bramy mostu Dockera (np. 172.17.0.1), a nie 127.0.0.1. Wpisy `ip=` w dzienniku audytu nie są tam więc miarodajne. Zaufane proxy i `X-Forwarded-For` dojdą w Etapie 5.
- **Blokada może być nadużyta w obrębie tailnetu.** Uporczywy atakujący w tailnecie może utrzymywać blokadę znanego loginu (pojedyncza blokada ma maksymalnie 15 minut, ale można ją odnawiać kolejnymi porażkami). Około 40 porażek wystarcza, by zablokować wspólny kubełek IP, przez co logowanie wszystkich jest wstrzymane. Istniejące sesje nadal działają.
- **Argon2 jest ograniczony współbieżnie.** Haszowanie i weryfikacja haseł korzystają z semafora o rozmiarze min(max(CPU, 1), 4), więc lawina logowań nie wyczerpie pamięci. `Setup` sprawdza, czy konfiguracja już została wykonana, przed haszowaniem hasła (transakcyjna kontrola w bazie pozostaje zabezpieczeniem ostatecznym).
- Blokada loginu pozwala atakującemu chwilowo zablokować znane konto. Blokada jest ograniczona do 15 minut.

## Zgłaszanie podatności

Opisz problem w prywatnym zgłoszeniu (GitHub Security Advisories) zamiast publicznego issue.
