# Security

Terralist is designed to run as a private registry for trusted users. It is **not** hardened to be exposed directly to the public internet, and we strongly recommend against deploying it that way.

Run Terralist behind your own network boundary (VPN, private network, or an authenticating reverse proxy) and treat every authenticated tenant as a party that can reach the server, not just the registry API. Several capabilities, such as publishing a module from a remote URL, cause the server to act on tenant-supplied input.

To report a vulnerability in Terralist, follow the [security policy](https://github.com/terralist/terralist/security/policy). Do not open a public issue.

## Threats and mitigations

### Server-side request forgery through artifact fetching

When a module or provider is published, the tenant supplies a download URL that Terralist fetches server-side and stores as a retrievable artifact. Without restrictions, a tenant with write access to a single authority can point that URL at an internal service or a cloud metadata endpoint (for example `http://169.254.169.254/`), and the response is exfiltrated back through the normal download endpoint.

Terralist refuses to fetch from private, loopback, link-local and unspecified addresses by default. The check runs against the resolved IP at connection time, so it also covers redirect targets and is not bypassable through DNS rebinding.

This behavior is controlled by [`fetch-allow-private-addresses`](../configuration.md#fetch-allow-private-addresses), which defaults to `false`.

#### Serving artifacts from a private network

If you host your module or provider artifacts on a host that only has a private address (for example an internal artifact server inside your cluster), the default behavior will block those fetches. In that case, set `fetch-allow-private-addresses` to `true`.

Enabling this removes the protection above for every fetch, so only do this when the network the registry can reach is itself trusted.

### Running behind a cache or CDN

Responses under `/v1` (the API) and `/providers` (the provider network mirror) depend on the caller's credentials and permissions. If a shared cache stores one of these responses, another caller may receive it.

Terralist sends these responses with the `Cache-Control: no-store` header. This header tells caches not to store the response. However, some caches and CDNs can be configured to ignore this header. For example, Amazon CloudFront ignores `no-store` when the minimum TTL is greater than zero (see [Manage how long content stays in the cache](https://docs.aws.amazon.com/AmazonCloudFront/latest/DeveloperGuide/Expiration.html)).

If you put a cache or CDN in front of Terralist, check that it does not store responses for these routes. For example, set the minimum TTL to zero, or turn off caching for these routes.
