#!/usr/bin/env bash
# Creates a Git repository with enough history to try `mergediff log` (or:
# make dev-log): about 300 commits on main, by four authors, one an hour
# up to a fixed date, so the list pages; every 50th is a merge of a short
# branch; tags; a remote-tracking ref; and branch feature/checkout with a
# few commits of its own (try: mergediff log main..feature/checkout).
# Commits touch src/, docs/ or README.md, so `-- src` limits the list;
# every hundredth from #98 changes two files. Branch feature/checkout-session
# leaves main three commits back and changes files in every way (modified,
# added, deleted, renamed, mode only, binary, symlink): try
# mergediff compare main...feature/checkout-session (or: make dev-compare).
# Usage: log-repo.sh DIR   (DIR must not exist or be empty)
set -eu

dir=${1:?usage: log-repo.sh DIR}
if [ -e "$dir" ] && [ -n "$(ls -A "$dir" 2>/dev/null)" ]; then
  echo "log-repo.sh: $dir is not empty" >&2
  exit 2
fi
mkdir -p "$dir"
cd "$dir"

# Ignore the user's Git configuration (signing, hooks, autocrlf).
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_COMMITTER_NAME="Rina Setiawan" GIT_COMMITTER_EMAIL=rina@example.invalid
git init -q
git symbolic-ref HEAD refs/heads/main

authors=("Rina Setiawan <rina@example.invalid>" "Bayu Pranoto <bayu@example.invalid>"
  "Sari Wulandari <sari@example.invalid>" "dependabot[bot] <bot@example.invalid>")
subjects=("Tidy the cart totals" "Retry idempotent payment requests on 409"
  "Bump stripe-java" "Rename CartService to CheckoutService" "Document the checkout flow"
  "Show the session expiry in the summary" "Remove the legacy cart calculator"
  "Add a checkout session repository" "Log the gateway's request id" "Fix rounding of discounts")
files=("src/main/java/shop/checkout/CheckoutService.java" "src/main/java/shop/payment/Gateway.java"
  "docs/checkout.md" "README.md" "src/main/resources/application.yml")

end=$(( $(date +%s) / 3600 * 3600 - 3600 ))   # the newest commit: an hour ago
n=300
mark=0
# blob TEXT: writes the data block of an inline file.
data() { printf 'data %d\n%s\n' "${#1}" "$1"; }

{
  prev=
  for ((i = 1; i <= n; i++)); do
    when=$((end - (n - i) * 3600))
    who=${authors[$((i % 4))]}
    file=${files[$((i % 5))]}
    if ((i % 50 == 0)); then
      # A short branch of two commits, merged with --no-ff.
      b1=$((mark + 1)) b2=$((mark + 2))
      for k in 1 2; do
        mark=$((mark + 1))
        printf 'commit refs/heads/topic-%d\nmark :%d\n' "$i" "$mark"
        printf 'author %s %d +0700\ncommitter %s %d +0700\n' "$who" $((when - 120 + k)) "$who" $((when - 120 + k))
        data "Topic $i: step $k"
        if ((k == 1)); then printf 'from :%d\n' "$prev"; else printf 'from :%d\n' "$b1"; fi
        printf 'M 644 inline src/main/java/shop/topic/Topic%d.java\n' "$i"
        data "class Topic$i { int step = $k; }"
      done
      mark=$((mark + 1))
      printf 'commit refs/heads/main\nmark :%d\n' "$mark"
      printf 'author %s %d +0700\ncommitter %s %d +0700\n' "$who" "$when" "$who" "$when"
      data "Merge branch 'topic-$i'"
      printf 'from :%d\nmerge :%d\n' "$prev" "$b2"
      # fast-import does not merge trees: the merge takes the topic's file.
      printf 'M 644 inline src/main/java/shop/topic/Topic%d.java\n' "$i"
      data "class Topic$i { int step = 2; }"
      prev=$mark
      continue
    fi
    mark=$((mark + 1))
    printf 'commit refs/heads/main\nmark :%d\n' "$mark"
    printf 'author %s %d +0700\ncommitter %s %d +0700\n' "$who" "$when" "$who" "$when"
    data "${subjects[$((i % 10))]} (#$i)

Change $i of the sample history. The body has a second line so the
header's message preview has something to show."
    [ -n "$prev" ] && printf 'from :%d\n' "$prev"
    printf 'M 644 inline %s\n' "$file"
    data "revision $i of $file"
    if ((i % 100 == 98)); then # two files, for next file in a Show window
      printf 'M 644 inline src/main/java/shop/payment/RequestId.java\n'
      data "class RequestId { int revision = $i; }"
    fi
    prev=$mark
    if ((i == 250)); then echo "reset refs/tags/v2026.11.24"; printf 'from :%d\n\n' "$mark"; fi
    if ((i == 290)); then echo "reset refs/remotes/origin/main"; printf 'from :%d\n\n' "$mark"; fi
  done
  # feature/checkout: four commits from main's tip.
  base=$prev
  for k in 1 2 3 4; do
    mark=$((mark + 1))
    when=$((end + k * 600))
    printf 'commit refs/heads/feature/checkout\nmark :%d\n' "$mark"
    printf 'author %s %d +0700\ncommitter %s %d +0700\n' "${authors[0]}" "$when" "${authors[0]}" "$when"
    data "Checkout step $k: add the Stripe session"
    printf 'from :%d\n' "$base"
    printf 'M 644 inline src/main/java/shop/checkout/CheckoutSession%d.java\n' "$k"
    data "class CheckoutSession$k {}"
    base=$mark
  done
} | git fast-import --quiet

git tag -a v1.0 -m "version 1.0" main~100
git reset -q --hard main
for b in $(git for-each-ref --format='%(refname:short)' 'refs/heads/topic-*'); do git branch -q -D "$b"; done

# feature/checkout-session, made in the working tree (binary files, symlinks
# and modes are simpler there), three commits from main~3.
git checkout -q -b feature/checkout-session main~3
# commit WHEN SUBJECT: commits everything as Dimas, WHEN seconds after the end.
commit() {
  GIT_AUTHOR_NAME="Dimas Prakoso" GIT_AUTHOR_EMAIL=dimas@example.invalid \
    GIT_AUTHOR_DATE="@$((end + $1)) +0700" GIT_COMMITTER_DATE="@$((end + $1)) +0700" \
    git -c commit.gpgsign=false commit -q -m "$2"
}
mkdir -p src/main/java/shop/checkout/service src/main/resources/db/migration
cat >src/main/java/shop/checkout/service/CheckoutSessionRepository.java <<'JAVA'
package shop.checkout.service;

import java.time.Instant;
import java.util.Optional;

/** Stores checkout sessions until they expire. */
public interface CheckoutSessionRepository {
    void save(CheckoutSession session);

    Optional<CheckoutSession> find(String id);

    int deleteExpired(Instant now);
}
JAVA
cat >src/main/resources/db/migration/V42__add_checkout_session_table.sql <<'SQL'
CREATE TABLE checkout_session (
    id          VARCHAR(64) PRIMARY KEY,
    cart_id     BIGINT      NOT NULL,
    expires_at  TIMESTAMP   NOT NULL
);
CREATE INDEX checkout_session_expires_at ON checkout_session (expires_at);
SQL
git rm -q src/main/java/shop/topic/Topic50.java
git add -A
commit 600 "Add the checkout session repository and table"
git mv src/main/java/shop/payment/Gateway.java src/main/java/shop/payment/StripeGateway.java
chmod +x src/main/resources/application.yml
git add -A
commit 1200 "Rename the gateway to StripeGateway"
cat >src/main/java/shop/checkout/CheckoutService.java <<'JAVA'
package shop.checkout;

/** Starts checkout sessions and expires stale ones. */
class CheckoutService {
    private final CheckoutSessionRepository sessions;

    CheckoutService(CheckoutSessionRepository sessions) {
        this.sessions = sessions;
    }

    CheckoutSession start(long cartId) {
        CheckoutSession s = CheckoutSession.forCart(cartId);
        sessions.save(s);
        return s;
    }
}
JAVA
mkdir -p frontend/public/images
printf '\x89PNG\r\n\x1a\n\0\0\0\rIHDR\0\0\0\x01' >frontend/public/images/checkout-banner@2x.png
ln -s checkout.md docs/current.md
printf '%s\n' "# Shop" "" "Checkout uses Stripe sessions that expire after 30 minutes." >README.md
git add -A
commit 1800 "Stripe checkout session: persist and expire sessions"
git checkout -q main
echo "log-repo.sh: $(git rev-list --count --all) commits in $dir"
