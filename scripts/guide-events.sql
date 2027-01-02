-- Run with psql against self-hosted Umami, supplying from_utc and to_utc
-- as ISO timestamps with offsets. Use one half-open interval for the report.
-- A view is a distinct opted-in page observed during this interval. The SDK
-- may lose the initial event, so any action on that same page is evidence
-- of a view. Do not sum per-day distinct counts across a larger interval.
-- Keys identify neither people nor sign-ups. Use the independent OAuth
-- counters and user_acquisition for those cohorts.
WITH events AS (
  SELECT e.event_id, e.url_path, e.event_name,
         max(d.string_value) FILTER (WHERE d.data_key = 'page_key') AS page_key,
         max(d.string_value) FILTER (WHERE d.data_key = 'source') AS source
    FROM website_event e
    JOIN event_data d ON d.website_event_id = e.event_id AND d.website_id = e.website_id
   WHERE e.website_id = 'd4fa9d69-8b07-4d27-98e6-0b611eeaa707'
     AND e.hostname = 'tg.mctl.ai'
     AND e.created_at >= :'from_utc'::timestamptz AND e.created_at < :'to_utc'::timestamptz
     AND e.url_path IN ('/', '/docs', '/docs/claude', '/docs/chatgpt')
     AND e.event_name IN ('guide-view', 'guide-copy', 'guide-manual-intent',
                          'guide-open-claude', 'guide-open-chatgpt')
     AND d.data_key IN ('page_key', 'source')
   GROUP BY e.event_id, e.url_path, e.event_name
)
SELECT url_path, source, count(DISTINCT page_key) AS viewed_pages,
       count(DISTINCT page_key) FILTER (WHERE event_name = 'guide-view') AS explicit_views,
       count(DISTINCT page_key) FILTER (WHERE event_name = 'guide-copy') AS pages_with_copy,
       count(*) FILTER (WHERE event_name = 'guide-copy') AS successful_copies,
       count(*) FILTER (WHERE event_name = 'guide-manual-intent') AS manual_prompts,
       count(*) FILTER (WHERE event_name = 'guide-open-claude') AS claude_clicks,
       count(*) FILTER (WHERE event_name = 'guide-open-chatgpt') AS chatgpt_clicks
  FROM events
 WHERE page_key ~ '^[a-f0-9-]{36}$' AND source IN ('google', 'other', 'unknown')
 GROUP BY url_path, source ORDER BY url_path, source;
