# API

Kontrakt jest w [`api/openapi.yaml`](../api/openapi.yaml) i jest sprawdzany testem `TestRoutesMatchOpenAPI`: każda zarejestrowana trasa musi być opisana i odwrotnie.

Zasady ogólne:
- JSON pod `/api/v1`, błędy w formacie `{"code","message","details"}`.
- Sesja w ciastku `homie_session`. Żądania modyfikujące wymagają nagłówka `X-CSRF-Token` (wartość z `GET /auth/me` lub ciastka `homie_csrf`).
- Zaproszenia: `GET /auth/invitations/{token}` (podgląd) i `POST /auth/invitations/{token}/accept` (przyjęcie) nie wymagają sesji; wystawianie i unieważnianie (`/auth/invites`) wymaga sesji.

```mermaid
sequenceDiagram
    participant C as Klient
    participant S as API
    C->>S: POST /auth/login
    S-->>C: 204 + ciastka sesji i CSRF
    C->>S: GET /auth/me
    S-->>C: profil + csrfToken
    C->>S: POST /auth/invites (X-CSRF-Token)
    S-->>C: 201 + token zaproszenia
```

## Zasoby

Wszystkie trasy wymagają sesji, a metody modyfikujące także `X-CSRF-Token`. Wszyscy członkowie gospodarstwa edytują przepisy, plan i listę zakupów; role, członków i zaproszenia zmienia tylko administrator.

| Trasa | Opis |
|---|---|
| `GET /household/members` | członkowie gospodarstwa (np. do wyboru kucharza) |
| `PATCH /household/members/{id}` | zmiana roli (admin); `409 last_admin` przy degradacji ostatniego administratora |
| `DELETE /household/members/{id}` | usunięcie członka (admin); kasuje jego sesje w gospodarstwie i czyści go jako kucharza we wpisach planu; `409 last_admin` dla ostatniego administratora |
| `GET /recipes`, `POST /recipes` | lista (bez składników i kroków) i tworzenie przepisu; składnik ma `name`, `quantity`, `unit` i opcjonalną `note` (uwaga do składnika, do 200 znaków) |
| `GET/PUT/DELETE /recipes/{id}` | odczyt, pełna zamiana i usunięcie; `409 in_use`, gdy przepis jest w planie |
| `POST /recipes/import/url` | szkic przepisu ze strony (`{"url"}`); niczego nie zapisuje; `422 import_blocked`, `import_unparsable`, `import_failed`, `504 import_timeout`; limit 10 na minutę na użytkownika (`429 rate_limited` + `Retry-After`) |
| `POST /recipes/import/text` | szkic przepisu z wklejonego tekstu (`{"text"}`, do 100 KB); niczego nie zapisuje; `422 import_unparsable` |
| `GET /products?q=`, `POST /products` | produkty gospodarstwa (wartości na 100 g, opcjonalnie gęstość i waga sztuki); `q` filtruje po nazwie i aliasach |
| `PUT/DELETE /products/{id}` | zmiana i usunięcie produktu |
| `GET/PUT /me/nutrition` | ustawienia konta: włączone śledzenie, dzienny cel (każda wartość opcjonalna) i opcjonalny `portionFactor` (`number` 0.25–5 albo `null` = skalowanie porcji wyłączone, domyślnie) |
| `GET /me/nutrition/days?from=&to=` | podsumowanie dni z zakresu (najwyżej 31 dni) względem celu; pusta lista `days`, gdy śledzenie jest wyłączone; każdy dzień ma `portionFactor` (odzwierciedlenie ustawienia) i wartości posiłków już przeskalowane współczynnikiem, dziennik jedzenia bez skalowania |
| `POST /me/food-log`, `DELETE /me/food-log/{id}` | dziennik jedzenia konta: produkt i ilość w `g` lub `szt` (`szt` tylko dla produktu z wagą sztuki) |
| `GET /plan/{week}` | wpisy planu tygodnia |
| `POST /plan/{week}/entries` | dodanie wpisu: przepis albo tekst wolny, slot, porcje, opcjonalnie kucharz; `kind` (`meal`, domyślnie; `prep`; `out`), `prepDishId` albo `freezerItemId` (dokładnie jedno, dla `prep`) i `outValues` (`kcal`, `protein`, `carbs`, `fat` na osobę, każda opcjonalna, dla `out`); opis: [mealprep.md](mealprep.md) |
| `PUT/DELETE /plan/{week}/entries/{id}` | zamiana i usunięcie wpisu |
| `POST /plan/{week}/copy` | kopiowanie wpisów z `fromWeek`; tylko na pusty tydzień, inaczej `409 conflict`; ten sam tydzień jako źródło i cel daje `422 invalid_input` |
| `GET /shopping?week=` | lista zakupów tygodnia: `{week, items, previousWeekUndone}`; `previousWeekUndone` to liczba posiłków z przepisem z poprzedniego tygodnia, które nie są oznaczone jako zrobione |
| `POST /shopping/generate` | generowanie z planu (`week`, opcjonalnie `from` i `to`); odpowiedź jak przy `GET /shopping` |
| `POST /shopping/items` | dodanie pozycji ręcznej |
| `PATCH /shopping/items/{id}` | samo `checked` przełącza odhaczenie; `name` + `quantity` + `unit` razem edytują pozycję ręczną |
| `DELETE /shopping/items/{id}` | usunięcie pozycji |
| `POST /shopping/move-to-pantry` | `{"week"}`: dodaje odhaczone, jeszcze nieprzeniesione pozycje z ilością do spiżarni; zwraca `{"moved": n}`, ponowne wywołanie daje `moved` 0 |
| `GET /pantry`, `POST /pantry` | pozycje spiżarni i `reviewedAt` (`null`, gdy nie było przeglądu); dodanie: `productId` albo `name` (nazwa pasująca do produktu lub aliasu używa go, nieznana tworzy produkt), `quantity`, `unit`, `expiresOn` (`RRRR-MM-DD`), `staple`; dla pary produkt + jednostka dodanie do istniejącej zwiększa ilość |
| `PUT/DELETE /pantry/{id}` | pełna zamiana ilości, jednostki, daty ważności i `staple` (produkt się nie zmienia); `409 conflict`, gdy produkt ma już pozycję w tej jednostce |
| `POST /pantry/review` | zapisuje datę przeglądu spiżarni; zwraca `{"reviewedAt"}` |
| `GET /prep/sessions`, `POST /prep/sessions` | sesje gotowania z daniami i rozliczeniem porcji (`portions`, `writtenOff`, `allocated`, `frozen`, `remaining`, `allocations`); dodanie: `date`, `name`, opcjonalnie `week` (poniedziałek; domyślnie tydzień wynikający z daty) |
| `PUT/DELETE /prep/sessions/{id}` | zamiana (`date`, `name`, `week`, `cooked`); `cooked: true` zdejmuje składniki ze spiżarni, `false` je zwraca (`500 pantry_failed` przy błędzie spiżarni); usunięcie sesji z przydziałami daje `409 in_use`; usunięcie ugotowanej sesji najpierw oddaje zapasy |
| `POST /prep/sessions/{id}/dishes` | dodanie dania: `recipeId`, `portions` |
| `PUT/DELETE /prep/dishes/{id}` | zmiana `portions` i `writtenOff`; usunięcie dania z przydziałami daje `409 in_use`. W ugotowanej sesji dodanie, usunięcie lub zmiana porcji dania przelicza spiżarnię (`500 pantry_failed` przy błędzie) |
| `POST /prep/dishes/{id}/freeze` | `{"portions", "frozenOn"}` (`frozenOn` opcjonalne, `RRRR-MM-DD`, domyślnie dziś na serwerze; aplikacja wysyła lokalną datę przeglądarki): przenosi pozostałe porcje do zamrażalki; zwraca pozycję zamrażalki |
| `GET /freezer`, `POST /freezer` | pozycje zamrażalki (`{"items"}`) i dodanie ręczne: `portions`, opcjonalnie `recipeId`, `label` (domyślnie tytuł przepisu), `frozenOn` (domyślnie dziś) |
| `PUT/DELETE /freezer/{id}` | zamiana i usunięcie pozycji; usunięcie pozycji z przydziałami daje `409 in_use` |
| `GET /documents?q=&category=&expiring_within=` | lista dokumentów widocznych dla wołającego (wrażliwe — tylko administrator); filtry: `q` (tytuł, wystawca, numer, tagi), `category`, `expiring_within` (dni; `validUntil` między dziś a dziś+N); sortowanie: termin ważności rosnąco (bez terminu na końcu), potem od najnowszych; lista nie zapisuje zdarzeń audytu |
| `POST /documents` | wgranie dokumentu: `multipart/form-data` (pole `file` + pola metadanych); typ pliku wykrywany po treści (PDF/JPEG/PNG, obrazy bez EXIF/GPS po ponownym zapisie), limit 25 MB; `sensitive` ustawia tylko administrator |
| `GET/DELETE /documents/{id}` | metadane (zapisuje zdarzenie audytu `document_opened`) i usunięcie dokumentu razem z zaszyfrowanym plikiem; dokument wrażliwy widzi i usuwa tylko administrator (dla członka `404`) |
| `GET /documents/{id}/file` | pobranie odszyfrowanego pliku (zdarzenie `document_downloaded`); zawsze jako załącznik (`Content-Disposition: attachment`), bez cache |
| `PATCH /documents/{id}` | zmiana metadanych (plik bez zmian): pola nieobecne zostają, puste daty czyszczą wartość, `tags` to pełna nowa lista; zmiana `sensitive` tylko dla administratora (`403`) |
| `GET/PUT /household/settings` | ustawienia gospodarstwa: `{"name", "portionsPerMeal"}`; `PUT` zmienia tylko przesłane pola. `portionsPerMeal` (1-20, domyślnie 2) ustawia każdy członek, `name` (1-100 znaków) tylko administrator (`403 forbidden`) |
| `POST /products/{id}/assign` | `{"name", "recipeIds"}`: wiąże składniki o tej nazwie w podanych przepisach z produktem i zapamiętuje nazwę jako alias; zwraca `{"updated", "aliasAdded", "aliasConflict"}` (`aliasConflict` to nazwa produktu, który już ma ten alias, albo pusty tekst) |
| `GET /products/{id}/usage` | `{"recipes", "pantry", "foodLog", "shopping"}`: liczba odwołań do produktu |
| `POST /products/{id}/merge` | `{"absorbIds"}` (1-20): scala wskazane produkty w ten bez gubienia danych; zwraca `{"repointed": {"recipes", "pantry", "foodLog", "shopping"}, "skippedAliases"}`; nieznany albo już scalony produkt daje `404 not_found` |
| `GET/PUT/DELETE /household/assistant` | asystent produktów (OpenRouter): `GET` zwraca `{"configured", "keyHint", "model", "defaultModel"}` (klucz nigdy nie wychodzi, `keyHint` to ostatnie 4 znaki); `PUT {"key"?, "model"}` zmienia ustawienia, tylko administrator (brak `key` zostawia klucz, pusty go usuwa, pusty `model` daje model domyślny); `DELETE` usuwa klucz i zostawia model (`204`), tylko administrator |
| `POST /household/assistant/test` | sprawdza klucz i model jednym zapytaniem (`204`) |
| `POST /assistant/ingredients` | `{"ingredients": [{"name", "quantity", "unit"}]}` (do 25): propozycje produktów `{"suggestions": [{"name", "kind" (`existing`, `new`, `none`), "productId", "productName", "newProduct", "reason"}]}`; nic nie jest zapisywane |
| `GET /assistant/ingredient-candidates` | `{"candidates": [{"name", "normalizedName", "currentProductId", "recipeIds", "recipeTitles"}]}`: składniki wartych sprawdzenia, bez wywołania modelu |
| `GET /assistant/product-batches` | `{"batches": [[id, ...]]}`: podział produktów na partie dla `duplicates` (partie mogą mieć wspólny produkt), bez wywołania modelu |
| `POST /assistant/duplicates` | `{"productIds"}` (do 80): `{"groups": [{"keepId", "absorbIds", "reason"}]}`; nic nie jest scalane |
| `GET /tasks`, `POST /tasks` | lista zadań (`{"items"}`) z filtrami `status` (`open\|done\|cancelled\|all`, domyślnie `open`), `assignee_id`, `category`, `due_before`, `overdue` oraz tworzenie zadania (`title`, opcjonalnie `description`, `assigneeId`, `dueDate`, `priority`, `category`, `recurrenceInterval`, `recurrenceUnit`) |
| `GET/PATCH/DELETE /tasks/{id}` | odczyt, częściowa aktualizacja i usunięcie zadania; `status: "done"` zapisuje `doneAt`/`doneBy` i dla zadań cyklicznych tworzy w tej samej transakcji następne otwarte zadanie (`max(dueDate, dziś) + interwał`), `status: "open"` czyści `doneAt`/`doneBy` |
| `GET /payments`, `POST /payments` | lista płatności (domyślnie `status=pending`; filtry `status`, `direction`, `category`, `due_before`, `overdue`) i dodanie płatności (`title`, `direction`, `amountCents`, opcjonalnie `category`, `dueDate`, `recurInterval`, `recurUnit`, `notes`) |
| `GET/PATCH/DELETE /payments/{id}` | odczyt, częściowa zmiana (oznaczenie cyklicznej jako `paid` tworzy następną instancję `pending` w `next`; `pending` czyści `paidOn`/`paidBy`) i usunięcie płatności |
| `GET /payments/summary?month=YYYY-MM` | bilans miesiąca z opłaconych pozycji (`paidOn`): `{"inCents", "outCents", "byCategory"}` |
| `GET /household/calendar-token` | stan tokenu kanału iCal (admin): `{"active": true\|false}` (bez samego tokenu) |
| `POST /household/calendar-token` | wygenerowanie lub rotacja tokenu kanału iCal (admin): zwraca jednorazowo `{"token", "feedPath"}` i unieważnia poprzedni token |
| `DELETE /household/calendar-token` | cofnięcie tokenu kanału iCal (admin), `204` |
| `GET /calendar/{token}.ics` | publiczny kanał iCal (`text/calendar; charset=utf-8`), bez sesji i ciastek; błędny lub cofnięty token zwraca `404` |

Wywołania modelu (`test`, `ingredients`, `duplicates`) mają wspólny z importem limit 10 na minutę na użytkownika i mogą trwać do 60 s. Błędy asystenta: `409 assistant_not_configured` (brak klucza), `502 assistant_bad_key` (klucz odrzucony), `502 assistant_no_credit` (brak środków na koncie), `502 assistant_bad_model` (OpenRouter nie zna modelu albo model nie obsługuje odpowiedzi JSON), `502 assistant_unavailable` (OpenRouter niedostępny albo odpowiedź nie do użycia).

`{week}` to poniedziałek w formacie `YYYY-MM-DD`; inna data daje `422 invalid_input`.

### Reguły i uwagi

- Pozycje wygenerowane są tylko do odhaczania; edycja wygenerowanej pozycji daje `422 invalid_input`. Pozycje ręczne można edytować i usuwać.
- Regeneracja zachowuje pozycje ręczne oraz `id` i `checked` pozycji wygenerowanych o niezmienionej nazwie, jednostce i ilości. Zmiana ilości zeruje odhaczenie.
- Generowanie z zakresem dni (`from`, `to`) zastępuje wygenerowane pozycje całego tygodnia pozycjami z tego zakresu.
- Przepis ma opcjonalne `nutrition` (`kcal`, `protein`, `carbs`, `fat` na porcję) i `ingredients[].productId` (zapamiętany produkt). Tylko w odpowiedziach `GET` są `nutritionPerPortion` (wartości wraz ze źródłem każdej) i `ingredients[].matchedProductId`; szkic importu też ma `nutrition`. Opis: [nutrition.md](nutrition.md).
- Spiżarnia: ilości są zapisywane w jednostkach bazowych (`kg` jako `g`, `l` jako `ml`); `quantity` 0 jest dozwolone, pozycja ze `staple: true` nie ma ilości (`quantity: null`). Pozycja listy zakupów ma `haveQuantity` (zapas odjęty od wiersza, w jednostce pozycji; `null`, gdy brak) i `moved` (już przeniesiona do spiżarni); wiersz w pełni pokryty ma `quantity` 0. Zapis wpisu planu z `done: true` zdejmuje składniki ze spiżarni, a z `done: false` je zwraca; opis: [pantry.md](pantry.md).
- Meal prep: wpis planu ma `kind` (`meal`, `prep`, `out`), `prepDishId`, `freezerItemId` i `outValues` (`null`, gdy nie dotyczy). Wpis `prep` bierze porcje z dania albo pozycji zamrażalki (nie więcej niż zostało; domyślnie `portionsPerMeal`), `out` ma opcjonalny opis w `freeText`, `servings` 1 i wartości na osobę. Zapis wpisu (`PUT`) zastępuje go w całości, więc trzeba odesłać także `kind` i powiązanie. „Zrobione" na wpisie `prep` nie rusza spiżarni, a kopiowanie tygodnia pomija wpisy `prep`. Opis: [mealprep.md](mealprep.md).
- `sourceUrl` przepisu musi być adresem `http` lub `https` (albo pusty).

Szczegóły formatu i ograniczeń importu: [import.md](import.md).

### Dokumenty (Sejf)

Dokument to plik (PDF/JPEG/PNG do 25 MB) plus metadane. Treść pliku jest szyfrowana DEK-iem gospodarstwa i ląduje pod katalogiem plików (`files/documents/`), w bazie zostają tylko metadane; nazwa oryginalna służy wyłącznie do wyświetlenia (na dysku jest losowy identyfikator). Szczegóły bezpieczeństwa: [Bezpieczeństwo](security.md#dokumenty-sejf).

```json
{
  "id": "…",
  "title": "Polisa mieszkaniowa",
  "category": "insurance",
  "issuer": "PZU",
  "number": "PL-001",
  "issuedOn": "2026-01-31",
  "validFrom": "2026-02-01",
  "validUntil": "2027-01-31",
  "notes": "",
  "tags": ["dom", "ubezpieczenie"],
  "sensitive": false,
  "originalFilename": "polisa.pdf",
  "contentType": "application/pdf",
  "size": 12345,
  "sha256": "…",
  "createdBy": "…",
  "createdAt": "2026-11-01T12:00:00Z",
  "updatedAt": "2026-11-01T12:00:00Z"
}
```

- Kategorie: `identity`, `property`, `vehicle`, `insurance`, `warranty`, `health`, `contract`, `other`.
- Daty (`issuedOn`, `validFrom`, `validUntil`) to `RRRR-MM-DD` albo `null`; `validUntil` nie może być wcześniejsze niż `validFrom`.
- Upload to `multipart/form-data`: pole `file` plus metadane jako form values (`tags` rozdzielane przecinkami, `sensitive` jako `true`/`false`); wgranie wymaga nagłówka `X-CSRF-Token` jak każda zmiana.
- Typ pliku jest rozpoznawany wyłącznie po treści (deklaracja klienta jest ignorowana): obrazy są zapisywane od nowa bez EXIF/GPS, PDF przechodzi bez zmian (metadane PDF zostają — świadome ograniczenie).
- Dokument `sensitive` widzi i usuwa wyłącznie administrator; dla członka zachowuje się jak nieistniejący (`404`). Zmiana flagi `sensitive` (upload albo PATCH) poza administracją daje `403`.
- Szczegóły i pobranie pliku zapisują zdarzenia audytu (`document_opened`, `document_downloaded`); lista — nie.

### Kalendarz (iCal)

- Trasy zarządzania tokenem (`/household/calendar-token`) są dostępne wyłącznie dla administratora (`403` dla członka) i wymagają `X-CSRF-Token` przy `POST` i `DELETE`. Operacje zapisują zdarzenia audytu `calendar_token_rotated` i `calendar_token_revoked`.
- `POST /household/calendar-token` generuje losowy 256-bitowy token (`base64url`, 43 znaki) i zwraca go **jednorazowo** wraz ze ścieżką `feedPath` (`/api/v1/calendar/<token>.ics`). W bazie zapisywany jest wyłącznie hash SHA-256.
- `GET /calendar/{token}.ics` to trasa publiczna (do subskrypcji w Google Calendar, Apple Calendar itp.) zwracająca `text/calendar; charset=utf-8` (RFC 5545, końce linii CRLF, zawijanie linii >75 oktetów, zdarzenia całodniowe `DTSTART;VALUE=DATE`) z nagłówkiem `Cache-Control: no-store`.
- **Zakres i ograniczenia**:
  - okno czasowe: od **dziś − 14 dni** do **dziś + 120 dni**;
  - zawiera: posiłki z planu (z nazwą kucharza), otwarte zadania z terminem, płatności `pending` z terminem oraz **wyłącznie niewrażliwe** dokumenty (`sensitive = 0`) z `validUntil` w oknie (dokumenty wrażliwe nigdy nie trafiają do kanału);
  - **token daje pełny odczyt wszystkich nie-wrażliwych danych gospodarstwa w tym oknie** — traktuj adres URL kanału jak hasło; w razie wycieku użyj rotacji (`POST`) lub cofnięcia (`DELETE`).

### Przypomnienia PWA (Web Push)

Wszystkie cztery trasy są prywatne (sesja + `X-CSRF-Token` dla metod modyfikujących) i działają **per użytkownik** (nie per gospodarstwo):

- `GET /me/reminders` → `{"enabled": bool, "hour": int, "vapidPublicKey": string, "pushActive": bool}` (`hour` 0–23, domyślnie `false` i `8`; `vapidPublicKey` to klucz publiczny P-256 w `base64url` lub pusty string przed pierwszym użyciem).
- `PUT /me/reminders` — ciało `{"enabled": bool, "hour": int}` (`hour` 0–23; `422 invalid_input` poza zakresem) → `200` z pełną odpowiedzią jak `GET`. Włączenie przypomnień leniwie inicjalizuje parę kluczy VAPID serwera.
- `POST /me/push-subscription` — ciało `{"endpoint": string, "keys": {"p256dh": string, "auth": string}}` (standard Push API; upsert po `(user, endpoint)`; `422 invalid_input` przy błędnym URL lub kluczach) → `204`.
- `DELETE /me/push-subscription?endpoint=<url>` → `204` (idempotentnie — brak subskrypcji także zwraca `204`).

Raz dziennie o ustawionej godzinie (strefa lokalna serwera) scheduler wysyła zaszyfrowany przegląd dnia (posiłki z kucharzem, zadania dziś + liczba zaległych, płatności `pending` dziś + suma zaległych PLN, niewrażliwe dokumenty wygasające w ciągu 7 dni). Jeśli w danym dniu nie ma żadnych pozycji, powiadomienie nie jest wysyłane.

### Sprzęty

Inwentarz sprzętów domowych z automatycznym wyliczaniem i śledzeniem gwarancji (wszystkie pola JSON w `camelCase`).

- `GET /api/v1/assets?q=&category=&warranty_expiring_within=N` — zwraca `{"items": [Asset]}` posortowane po `name ASC`, następnie `createdAt ASC`. Parametr `q` szuka (bez rozróżniania wielkości liter ASCII) w `name` oraz `serialNumber`, `category` filtruje po kategorii (`electronics`, `appliance`, `furniture`, `garden`, `vehicle`, `hobby`, `other`), a `warranty_expiring_within` (liczba całkowita `0..365`) ogranicza wyniki do sprzętów z `warrantyUntil` między dziś a `dziś + N` dni.
- `POST /api/v1/assets` — tworzy sprzęt (`201 Created` z obiektem `Asset`). Pola: `name` (wymagane, 1–200 znaków), opcjonalne `category` (domyślnie `other`), `purchasedOn` (`RRRR-MM-DD`), `priceCents` (`1..100000000`), `warrantyMonths` (`1..240`) **albo** `warrantyUntil` (`RRRR-MM-DD`, podanie obu daje `422`), `serialNumber` (≤100), `location` (≤100), `notes` (≤2000), `receiptDocumentId` (dokument tego gospodarstwa; dokument `sensitive` może podpiąć wyłącznie administrator — członek dostaje `403`). Gdy podano `warrantyMonths` i `purchasedOn`, serwer wylicza `warrantyUntil` z przycinaniem końca miesiąca (`warrantyMonths` bez `purchasedOn` daje `422`).
- `GET /api/v1/assets/{id}` — szczegóły sprzętu (`200 OK` lub `404`).
- `PATCH /api/v1/assets/{id}` — częściowa aktualizacja pól opcjonalnych (`null` czyści pola opcjonalne). Zmiana `purchasedOn` przy ustawionym `warrantyMonths` przelicza `warrantyUntil` od nowa.
- `DELETE /api/v1/assets/{id}` — usuwa sprzęt (`204 No Content`).

Pole `warrantyStatus` jest wyliczane serwerowo przy każdej odpowiedzi względem daty zegara serwera: `none` (brak `warrantyUntil`), `expired` (`warrantyUntil < dziś`), `expiring` (`dziś ≤ warrantyUntil ≤ dziś + 30 dni`), `active` (`warrantyUntil > dziś + 30 dni`). Daty gwarancji trafiają również do kanału iCal (`Gwarancja wygasa: <nazwa>`) oraz porannego przeglądu PWA (`Gwarancje (7 dni)`).

### Kody błędów

| Kod | HTTP | Kiedy |
|---|---|---|
| `invalid_input` | 422 | błędna walidacja (pola, `sourceUrl`, data tygodnia nie jest poniedziałkiem, edycja pozycji wygenerowanej, kopiowanie tygodnia na ten sam tydzień, pola dokumentu: długości, daty `RRRR-MM-DD`, tagi, kategoria, okno `expiring_within` 0–365) |
| `bad_request` | 400 | niepoprawny JSON w treści żądania |
| `not_found` | 404 | zasób nie istnieje lub należy do innego gospodarstwa; także dokument wrażliwy widziany przez członka (nie ujawniamy jego istnienia) |
| `conflict` | 409 | kopiowanie tygodnia na niepusty tydzień |
| `in_use` | 409 | usunięcie przepisu użytego w planie albo sesji, dania lub pozycji zamrażalki z przydziałami |
| `last_admin` | 409 | zmiana roli lub usunięcie ostatniego administratora |
| `forbidden` | 403 | brak uprawnień (np. członek zarządza rolami albo próbuje oznaczyć dokument jako wrażliwy) |
| `csrf` | 403 | brak lub błędny nagłówek `X-CSRF-Token` w żądaniu modyfikującym (także `POST /documents` z multipart) |
| `too_large` | 413 | treść żądania większa niż 1 MiB (JSON) albo plik dokumentu większy niż 25 MB |
| `unsupported_media_type` | 415 | brak nagłówka `Content-Type: application/json` (tras publicznych) albo `multipart/form-data` przy `POST /documents` |
| `unsupported_type` | 415 | wgrany plik nie jest PDF, JPEG ani PNG (typ rozpoznany po treści) albo obrazu nie da się zdekodować |
| `import_blocked` | 422 | adres importu wskazuje na zablokowany zakres (SSRF), także po przekierowaniu |
| `import_unparsable` | 422 | w źródle importu nie znaleziono przepisu |
| `import_failed` | 422 | nie udało się pobrać strony (status inny niż 2xx, zły typ treści, za duży plik, zbyt wiele przekierowań, błąd sieci) |
| `import_timeout` | 504 | strona nie odpowiedziała w 10 s |
| `pantry_failed` | 500 | zmiana wpisu planu, sesji lub dania ugotowanej sesji została zapisana, ale aktualizacja spiżarni (zdjęcie lub zwrot składników) się nie udała; ponowny zapis naprawia stan. Przy usuwaniu ugotowanej sesji nic nie zostało usunięte |
| `assistant_not_configured` | 409 | wywołanie modelu bez ustawionego klucza OpenRouter |
| `assistant_bad_key` | 502 | OpenRouter odrzucił klucz (401) |
| `assistant_no_credit` | 502 | brak środków na koncie OpenRouter (402) |
| `assistant_bad_model` | 502 | OpenRouter nie zna modelu albo model nie obsługuje odpowiedzi JSON (400, 404) |
| `assistant_unavailable` | 502 | OpenRouter nie odpowiada, przekroczył 60 s albo zwrócił niepoprawną odpowiedź |
| `internal` | 500 | nieoczekiwany błąd serwera (szczegóły tylko w dzienniku) |

Pozostałe kody (`unauthenticated`, `invalid_credentials`, `rate_limited` (też przy imporcie z linku, z nagłówkiem `Retry-After`), `login_taken`, `invite_invalid`, `setup_done`, `password_length`) dotyczą kont i sesji z Etapu 1.
