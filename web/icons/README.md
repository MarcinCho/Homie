# Ikony aplikacji (PWA)

`app-icon-full.svg` to źródło ikon ekranu początkowego: logo Mealplan na pełnym, kwadratowym tle
(iOS i Android same nadają kształt, więc ikona nie może mieć przezroczystych rogów).
`public/favicon-light.svg` (z zaokrągleniami) jest źródłem ikon „any".

Wygenerowane pliki w `public/` (po zmianie logo uruchom ponownie):

```bash
inkscape icons/app-icon-full.svg -w 180 -h 180 -o public/apple-touch-icon.png
inkscape icons/app-icon-full.svg -w 512 -h 512 -o public/icon-maskable-512.png
inkscape public/favicon-light.svg -w 192 -h 192 -o public/icon-192.png
inkscape public/favicon-light.svg -w 512 -h 512 -o public/icon-512.png
```
