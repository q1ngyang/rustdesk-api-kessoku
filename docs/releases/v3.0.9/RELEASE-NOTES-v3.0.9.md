# Kessoku v3.0.9

v3.0.9 is a local development candidate without release approval. It handles empty WebClient plaintext, early permission notices and native audit retries.

Use examples/combined for first install. Server Control adds identity checks, per-center relay trends, draft protection and generation readback. Reads coalesce on demand. History holds up to one hour, 256 series per center and 1201 points per series. Sampling pauses without active views and resets on process restart. Older agents may omit telemetry or write support. Device pagination is stable and deletion confirms target IDs. New installs default to GeoIP downloads off.

Release remains blocked by dependency findings in #19 CI and pending release evidence. Development images have no production digest.
