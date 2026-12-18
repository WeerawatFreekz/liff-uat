# th.json: stations, districts and sub-districts

Taken on 18 December 2026. Loaded by `../geo.go`.

- **Stations** (182, the ones open to passengers): order, names and lines from
  the operators' route maps, checked against OpenStreetMap. Positions are from
  Wikidata (CC0) where they agree with OpenStreetMap to within 150 m, else from
  OpenStreetMap (12 stations). The district is the one the station's
  point is in; some stand on the border of two.
  Contains information from OpenStreetMap, © OpenStreetMap contributors,
  available under the Open Database License (openstreetmap.org/copyright).
- **Districts and sub-districts** (77 provinces, 928, 7,436): from
  github.com/kongvut/thai-province-data, under the licence below. Two entries
  that are municipalities, not districts, are left out.

A station that opens: add one line to `stations`. `id` is kept in the database,
so never change or reuse one. `lines` counts from 0 in `lines`.

## Licence of thai-province-data

MIT License

Copyright (c) 2025 Kongvut Sangkla

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
