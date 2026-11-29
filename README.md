# Homie

[![ci](https://github.com/MarcinCho/Homie/actions/workflows/ci.yml/badge.svg)](https://github.com/MarcinCho/Homie/actions/workflows/ci.yml)
[![Licencja: MIT](https://img.shields.io/badge/licencja-MIT-blue.svg)](LICENSE)

Homie (dawniej Mealplan) to platforma HomeOps: zarządzanie domem jak projektem. Moduł **Jedzenie** to w pełni działający Mealplan — przepisy, plan tygodnia, lista zakupów, spiżarnia, meal prep i kalorie; kolejne moduły (Dokumenty, Zadania, Płatności, Kalendarz) powstaną w następnych etapach. Działa w przeglądarce na telefonie i komputerze, na własnym serwerze (selfhost), z bazą SQLite w jednym pliku (albo w Postgresie).

## Funkcje — moduł „Jedzenie"

- **Przepisy:** składniki, kroki, porcje i tagi. Import z linku do strony albo z wklejonego tekstu. Umiejętność dla Claude zamienia dowolny przepis na format do wklejenia, od razu z wyliczonymi kaloriami.
- **Plan tygodnia:** kto gotuje które danie i na ile porcji. Ekran „Dziś" pokazuje posiłki dnia.
- **Lista zakupów:** generowana z planu. Odejmuje to, co masz w spiżarni, a kupione rzeczy jednym kliknięciem przenosi do spiżarni.
- **Spiżarnia:** ilości, daty ważności, stały zapas i comiesięczny przegląd. „Zrobione" przy posiłku zdejmuje składniki ze spiżarni.
- **Meal prep:** sesje gotowania wielu dań naraz, rozdzielanie porcji na dni i zamrażalka.
- **Wartości odżywcze:** baza produktów z kaloriami i makro, dzienny cel dla każdego domownika, dziennik dopisanych przekąsek.
- **Asystent produktów (opcjonalny):** z kluczem OpenRouter podpowiada produkty dla składników, znajduje duplikaty w bazie produktów i pomaga je scalić. Niczego nie zapisuje bez zatwierdzenia.

## Platforma

- **Domownicy:** konta, zaproszenia (link ważny 72 godziny) i role.
- **Szyfrowanie w spoczynku:** sekrety (klucz OpenRouter, od Etapu 2 także dokumenty) są szyfrowane kluczem per gospodarstwo (AES-256-GCM), a klucz gospodarstwa — kluczem serwera trzymanym poza bazą; `homie backup` tworzy dodatkowo zaszyfrowane archiwum bazy i plików. Klucz serwera to nie zero-knowledge — ścieżka przejścia i model zagrożeń: [Model zagrożeń](docs/threat-model.md).
- **Sekcje:** Dziś, Jedzenie, Domownicy i Konto; kolejne moduły platformy dołączą do tej samej nawigacji.
- **Języki:** polski i angielski, przełączane na stronie logowania i na stronie Konto.

## Szybki start

Pełny przewodnik krok po kroku (Docker, Docker Compose, kod źródłowy, HTTPS przez Tailscale, kopie zapasowe): [Szybki start](docs/quickstart.md).

```bash
docker build -t homie .
docker run -d --name homie --restart unless-stopped -p 127.0.0.1:8080:8080 -v homie-data:/data -e HOMIE_COOKIE_SECURE=false homie
# otwórz http://localhost:8080 i utwórz konto administratora
```

`HOMIE_COOKIE_SECURE=false` służy tylko do testu po zwykłym HTTP. Na co dzień użyj HTTPS i usuń tę zmienną.

Jeśli wcześniej uruchamiałeś Mealplana: dane ma w wolumenie `mealplan-data`, a program domyślnie nadal używa pliku bazy `mealplan.db` — po zmianie nazwy niczego nie tracisz.

## Dokumentacja

Instalacja i działanie:
- [Szybki start (selfhost)](docs/quickstart.md)
- [Wdrożenie selfhost z Tailscale](docs/deployment-selfhost.md)
- [Tryby i konfiguracja](docs/modes.md)
- [Bezpieczeństwo](docs/security.md)
- [Model zagrożeń](docs/threat-model.md)

Funkcje:
- [Import przepisów i umiejętność Claude](docs/import.md)
- [Wartości odżywcze, baza produktów i asystent](docs/nutrition.md)
- [Spiżarnia](docs/pantry.md)
- [Meal prep i zamrażalka](docs/mealprep.md)

Dla programistów:
- [Architektura](docs/architecture.md)
- [Plan platformy Homie](docs/platform-plan.md)
- [API](docs/api.md)
- [Współpraca](CONTRIBUTING.md)

## Projekt

- [Kodeks postępowania](CODE_OF_CONDUCT.md)
- [Polityka bezpieczeństwa](SECURITY.md)
- [Lista zmian](CHANGELOG.md)
- [Roadmapa](docs/roadmap.md)

## Licencja

MIT, zobacz [LICENSE](LICENSE).
