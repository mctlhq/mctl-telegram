-- Run with psql against self-hosted Umami, supplying from_utc and to_utc
-- as ISO timestamps with offsets. Use one half-open interval for the report.
-- A view is a distinct opted-in page observed during this interval. The SDK
-- may lose the initial event, so any action on that same page is evidence
-- of a view. Do not sum per-day distinct counts across a larger interval.
-- Keys identify neither people nor sign-ups. Use the independent OAuth
-- counters and user_acquisition for those cohorts.
-- Raw action totals include partial events. Missing/invalid keys cannot
-- contribute to distinct page counts. Recheck incomplete events after
-- ingestion settles. A key can appear in multiple source groups when
-- source data is incomplete, so do not sum their distinct counts.
-- NULL means the exact distinct count is unavailable for that group.
-- Even a keyless copy proves at least one page was seen, but could be
-- another action on an already counted page. Never invent per-event keys.
WITH events AS (
  SELECT e.event_id, e.url_path, e.event_name,
         CASE WHEN count(*) FILTER (WHERE d.data_key = 'page_key') = 1
              THEN max(d.string_value) FILTER (WHERE d.data_key = 'page_key') END AS page_key,
         CASE WHEN count(*) FILTER (WHERE d.data_key = 'source') = 1
              THEN max(d.string_value) FILTER (WHERE d.data_key = 'source') END AS source
    FROM website_event e
    LEFT JOIN event_data d ON d.website_event_id = e.event_id AND d.website_id = e.website_id
                     AND d.data_key IN ('page_key', 'source')
   WHERE e.website_id = 'd4fa9d69-8b07-4d27-98e6-0b611eeaa707'
     AND e.hostname = 'tg.mctl.ai'
     AND e.created_at >= :'from_utc'::timestamptz AND e.created_at < :'to_utc'::timestamptz
     AND e.url_path IN ('/', '/docs', '/docs/claude', '/docs/chatgpt')
     AND e.event_name IN ('guide-view', 'guide-copy', 'guide-manual-intent',
                          'guide-open-claude', 'guide-open-chatgpt')
   GROUP BY e.event_id, e.url_path, e.event_name
), normalized AS (
  SELECT url_path, event_name,
         CASE WHEN source IN ('google', 'other', 'unknown') THEN source ELSE 'incomplete' END AS source,
         CASE WHEN page_key ~ '^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$'
              THEN page_key END AS page_key
    FROM events
)
SELECT url_path, source,
       CASE WHEN count(page_key) = count(*) THEN count(DISTINCT page_key) END AS viewed_pages,
       greatest(1, count(DISTINCT page_key)) AS min_viewed_pages,
       CASE WHEN count(*) FILTER (WHERE event_name = 'guide-view' AND page_key IS NULL) = 0
            THEN count(DISTINCT page_key) FILTER (WHERE event_name = 'guide-view') END AS explicit_views,
       CASE WHEN count(*) FILTER (WHERE event_name = 'guide-copy' AND page_key IS NULL) = 0
            THEN count(DISTINCT page_key) FILTER (WHERE event_name = 'guide-copy') END AS pages_with_copy,
       greatest(count(DISTINCT page_key) FILTER (WHERE event_name = 'guide-copy'),
                max((event_name = 'guide-copy')::int)) AS min_pages_with_copy,
       count(*) FILTER (WHERE event_name = 'guide-copy') AS successful_copies,
       count(*) FILTER (WHERE event_name = 'guide-manual-intent') AS manual_prompts,
       count(*) FILTER (WHERE event_name = 'guide-open-claude') AS claude_clicks,
       count(*) FILTER (WHERE event_name = 'guide-open-chatgpt') AS chatgpt_clicks,
       count(*) FILTER (WHERE page_key IS NULL OR source = 'incomplete') AS incomplete_events,
       count(*) FILTER (WHERE page_key IS NULL AND event_name = 'guide-copy') AS copies_without_key
  FROM normalized
 GROUP BY url_path, source ORDER BY url_path, source;
