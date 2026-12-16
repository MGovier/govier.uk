# Running govier.uk

## First-time setup

Do these in order. Steps 1 to 4 come before the first merge to `main`.

1. **Secure the accounts.** Add a passkey or hardware key to GitHub, Cloudflare
   and the domain registrar.
2. **Set up the domain in Cloudflare.** Add govier.uk and wait until it is
   active, then:
   - enable DNSSEC, adding the DS record at the registrar if asked;
   - turn on Always Use HTTPS;
   - keep features that add scripts to pages off, including automatic Web
     Analytics injection, Rocket Loader and Email Address Obfuscation.
3. **Create the deploy token.** In Cloudflare's account API tokens page, create
   a token with the `Edit Cloudflare Workers` policy, limited to this account.
   Remove every permission that deploying a Worker with static files does not
   need, including all DNS and zone permissions. If a deployment then reports a
   missing permission, add only that one and record it here.
4. **Create the GitHub environment.** In the repository settings, add an
   environment called `production` that only `main` can deploy to. Give it two
   secrets, `CLOUDFLARE_API_TOKEN` and `CLOUDFLARE_ACCOUNT_ID`. Do not add them
   as repository secrets, which any branch's workflow could read.

   On GitHub's free plan, environments work only in public repositories, so
   decide whether to make the repository public or pay for a plan first. If it
   is public on the free plan, do not make it private later: GitHub would then
   ignore the environment's secrets and protection rules.
5. **Deploy.** Merge the first pull request. The deployment creates a Worker
   called `govier-uk`. It has no public address yet.
6. **Attach the domain.** In the Worker's Domains & Routes settings, add
   `govier.uk` as a Custom Domain. If Cloudflare reports an existing DNS record
   for `govier.uk`, check what uses it before removing it.
7. **Redirect www.** Add a proxied DNS record for `www` (an `AAAA` record to
   `100::` works, because the redirect answers first). Then add a redirect rule:
   301 from `www.govier.uk` to `https://govier.uk`, keeping path and query.
8. **Protect `main`.** Require a pull request and the `build` check, and block
   force pushes. Like step 4, this needs a public repository or a paid plan.
9. **Protect email.** If the domain sends no email, add these TXT records:
   - `govier.uk`: `v=spf1 -all`
   - `_dmarc.govier.uk`: `v=DMARC1; p=reject`

   If it does send email, use the SPF, DKIM and DMARC settings from the email
   provider instead. The records above would stop that email being delivered.

`Strict-Transport-Security` is set in `static/_headers`. Keep Cloudflare's own
HSTS setting (SSL/TLS > Edge Certificates) off, because it overrides ours. Do
not add `includeSubDomains` or `preload` unless every subdomain supports HTTPS.

## Writing a post

Run `make hugo` once to install the pinned Hugo. Checks also need Go.

1. Create `content/posts/my-post/index.md`. The directory name becomes the
   address, `/posts/my-post/`. Put the post's images beside it.

   ```markdown
   ---
   title: My post
   date: 2026-12-20
   draft: true
   ---

   Hello.
   ```

2. Run `make serve` to preview it, including drafts and future-dated posts.
3. Remove `draft: true`, run `make check`, and open a pull request. Merging it
   publishes the post.

If the repository is public, drafts pushed to it can be read on GitHub.

A future-dated post does not publish itself. Once it is due, run the Site
workflow on `main` from the repository's Actions tab.

## Updating Hugo

In `tools/install-hugo.sh`, change the version and both hashes, taken from
`hugo_<version>_checksums.txt` on the release page. Then run `make hugo`,
`make test` and `make check`.

## Other updates

Dependabot proposes updates to the GitHub Actions, Wrangler and the checker's
HTML parser. Every month or two, check these by hand as well as Hugo:

- Go: the `go` line in `tools/sitecheck/go.mod`
- Node (use the LTS release): `node-version` in `.github/workflows/site.yml`
- The runner: `runs-on` in `.github/workflows/site.yml`

## When something goes wrong

- **Bad deployment:** revert the commit through a pull request.
- **`verify` fails:** the site is already live, so read what it reports.
  `differs from the build` on every page, with a `<script>` from another site,
  means a Cloudflare feature is changing pages: turn off the one named in
  [First-time setup](#first-time-setup) step 2. A header that is wrong
  everywhere usually means a Cloudflare zone setting is replacing the one in
  `static/_headers`: change the setting, or update `_headers` through a pull
  request, then re-run the workflow. HSTS is the exception: Cloudflare's own
  HSTS setting (SSL/TLS → Edge Certificates) may replace ours, as long as its
  max-age is at least six months (15552000 seconds). If a deployment had only just finished, the job already retried for
  three minutes; re-run it once before looking further.
- **Token may have leaked:** revoke it in Cloudflare first, then create a new
  one and update the `production` secret. Check the Worker's deployments for any
  you do not recognise.
