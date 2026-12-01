# testdata sources

- `pyphenology/`: pyPhenology's test datasets (Vaccinium and aspen), from
  https://github.com/sdtaylor/pyPhenology at commit d82af2f, under its MIT
  licence (see NOTICE).
- `noaa/normals-USW00013743.csv`: NOAA NCEI, U.S. Climate Normals
  1991-2020, daily, Washington Reagan National Airport, fetched
  2026-12-01 from
  https://www.ncei.noaa.gov/data/normals-daily/1991-2020/access/USW00013743.csv
  sha256 7f33c3cde9d1bc01966491543da70f1a58962a011f1d185a700e2cd457a833c3.
- `noaa/ghcnd-USW00013743.csv.gz`: NOAA NCEI, GHCN-Daily by station, the
  same station, fetched 2026-12-01 from
  https://www.ncei.noaa.gov/pub/data/ghcn/daily/by_station/USW00013743.csv.gz
  sha256 c073e9dbeed9db5042da3935c2a295728b3c56d9c20b0ca8b6a2c830191dca88.
  TMAX and TMIN are complete from 1942 to 2025; TAVG covers only 1937-44
  and 1999-2004 and is not used.
- `nps/peak-bloom-1921-2024.csv`: Yoshino cherry peak bloom at the Tidal
  Basin (70% of blossoms open), 1921-2024, as day of year, from the
  National Park Service and the National Cherry Blossom Festival as
  published by the EPA's Climate Change Indicators, figure 1, fetched
  2026-12-01 from
  https://www.epa.gov/system/files/other-files/2024-10/cherry-blossoms_fig-1.csv
  sha256 c171ed83a4138b9857942a15c15dda18e291c113dad9bacb40b40c87d3ddc2b8.

The NOAA, NPS and EPA files are works of the United States federal
government.
