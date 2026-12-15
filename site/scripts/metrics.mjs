// Private report. Run locally, never in the browser or during the Pages build.
const account = process.env.CLOUDFLARE_ACCOUNT_ID;
const token = process.env.ADAR_ANALYTICS_TOKEN;
const days = Number(process.argv[2] ?? 28);
if (!account?.match(/^[a-f0-9]{32}$/i) || !token) {
  console.error('Set CLOUDFLARE_ACCOUNT_ID and ADAR_ANALYTICS_TOKEN in your shell. See site/README.md.');
  process.exit(1);
}
if (!Number.isInteger(days) || days < 1 || days > 90) {
  console.error('Choose an integer from 1 to 90 days.');
  process.exit(1);
}
const response = await fetch('https://api.cloudflare.com/client/v4/accounts/' + account + '/analytics_engine/sql', {
  method: 'POST',
  headers: { Authorization: 'Bearer ' + token },
  body: `SELECT blob1 AS action, blob2 AS page, blob3 AS lang, blob4 AS source,
                blob5 AS installer, blob6 AS os, SUM(_sample_interval) AS hits
         FROM adar_site WHERE timestamp > NOW() - INTERVAL '${days}' DAY
         GROUP BY blob1, blob2, blob3, blob4, blob5, blob6 FORMAT JSON`,
});
if (!response.ok) {
  console.error('Cloudflare query failed (' + response.status + '). Check the account, Analytics read permission and adar_site dataset.');
  process.exit(1);
}
const { data } = await response.json();
console.log('Adar · last ' + days + ' days · page views, guide activity, download CTAs and installer clicks');
for (const dimensions of [['page', 'lang'], ['source'], ['os', 'installer']]) {
  const groups = new Map();
  for (const row of data) {
    if (dimensions.includes('os') && row.action !== 'download') continue;
    const label = dimensions.map((key) => row[key]).join(' / ');
    const counts = groups.get(label) ?? { view: 0, scroll75: 0, demo: 0, exercise: 0, command_copy: 0, cta: 0, download: 0 };
    counts[row.action] += Number(row.hits);
    groups.set(label, counts);
  }
  console.log(dimensions.join(' / '));
  console.table([...groups].map(([label, counts]) => dimensions.includes('os')
    ? { label, downloads: counts.download } : { label, ...counts })
    .sort((a, b) => (b.downloads ?? b.download) - (a.downloads ?? a.download) || b.view - a.view));
}
