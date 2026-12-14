# Adar website

Astro builds the site in `dist`. Cloudflare Pages deploys the `site` directory of this repository. Use Node 22.18+ and run `npm ci`, `npm run build` and `npm test` here. `npm run dev` serves the website without production analytics.

## What the website counts

Only `POST /metrics` on adargit.com runs a Pages Function. Static pages and links to GitHub Releases keep working independently of it. Production binds `SITE_METRICS` to the [Workers Analytics Engine](https://developers.cloudflare.com/analytics/analytics-engine/get-started/) dataset `adar_site`. Cloudflare creates the dataset on first write. Preview builds do not write to it.

- `view` counts a page load. Internal navigation can generate another page view.
- `cta` counts a click leading to the download section.
- `download` counts a click on an installer. It cannot confirm a completed transfer, installation or first launch.
- A download reached from a guide is credited to the preceding page in the same language. On that hop the page carries a short source category in `via`, removed on arrival. If the browser strips the referrer, attribution can be lost. Other internal navigation is grouped as internal. Direct includes unknown origins when the referrer was suppressed.

The dimensions in `blob1` through `blob6` are event, page key, language, source category, installer format and platform. `index1` is the page key. The collector uses fixed values. It does not record visitor IDs, IPs, browser signatures, raw referrers, query strings or repository names. It does not set cookies or use browser storage. It skips Do Not Track, Global Privacy Control and automated browsers. The app itself is unchanged. Cloudflare processes network requests and [retains Analytics Engine points for three months](https://developers.cloudflare.com/analytics/analytics-engine/limits/).

## Read the private report

### In the Cloudflare dashboard

Open **Storage & databases → Analytics Engine → adar_site** in the account that owns **Pages → adar**. In Studio, paste this query and select **Run**. This uses the dashboard session and needs no API token.

```sql
SELECT blob1 AS action, blob2 AS page, blob3 AS lang, blob4 AS source,
       blob5 AS installer, blob6 AS os, SUM(_sample_interval) AS hits
FROM adar_site
WHERE timestamp > NOW() - INTERVAL '28' DAY
GROUP BY blob1, blob2, blob3, blob4, blob5, blob6
```

For example, a row with `download`, `freeGit`, `es`, `github`, `deb`, `linux` counts clicks on the Debian package after visitors came from GitHub to the Spanish free Git client guide.

### From the terminal

Use the Cloudflare account that owns **Pages → adar**. Copy its account ID and create a [read-only token](https://developers.cloudflare.com/analytics/analytics-engine/sql-api/) limited to **Account → Account Analytics → Read** on that account. Keep the token local. Do not put it in Git, the Pages settings or a public environment variable.

In zsh, from the repository root, run the following. Input is hidden for the second prompt.

```sh
(
  read "CLOUDFLARE_ACCOUNT_ID?Cloudflare account ID: "
  read -s "ADAR_ANALYTICS_TOKEN?Read-only analytics token: "
  echo
  export CLOUDFLARE_ACCOUNT_ID ADAR_ANALYTICS_TOKEN
  npm --prefix site run metrics -- 28
)
```

The report groups the last 28 days by page and language, source, and platform and installer. Set the last argument to 1–90 days. Counts use Cloudflare’s sampling weight. They describe events, not unique visitors. The report runs locally and there is no public read endpoint.

## Search engines

Verify the domain `adargit.com` in [Search Console](https://search.google.com/search-console) with Google's DNS TXT record. Submit [the sitemap](https://adargit.com/sitemap.xml) under Sitemaps. In [Bing Webmaster Tools](https://www.bing.com/webmasters/), import the verified site from Google or verify it separately, then check the sitemap. The sitemap and language links use the same route definitions in `src/i18n/routes.ts`.
