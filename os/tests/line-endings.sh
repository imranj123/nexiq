#!/usr/bin/env bash
# Guard: everything Buildroot or the appliance executes must be stored with LF.
# core.autocrlf=true on Windows would otherwise convert it on checkout, and a
# CRLF script fails with: /usr/bin/env: 'bash\r': No such file or directory
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

assert_file .gitattributes
assert_grep .gitattributes '\*\.sh +text eol=lf' '.gitattributes pins LF for shell scripts'
# Files the appliance or the build container reads literally: systemd units,
# udev rules, NetworkManager/journald config, patches, sourced env files, C.
for ext in path service rules conf patch env c sql; do
  assert_grep .gitattributes "\\*\\.${ext} +text eol=lf" ".gitattributes pins LF for *.${ext}"
done

# Check what git will actually check out, not what is in the worktree.
bad=0
while IFS= read -r f; do
  [ -n "$f" ] || continue
  if git show ":$f" 2>/dev/null | head -c 4096 | grep -q $'\r'; then
    fail "$f is stored with CR characters"
    bad=$((bad+1))
  fi
done < <(git ls-files 'os/*.sh' 'os/**/*.sh' '*.sh' 2>/dev/null)
[ "$bad" -eq 0 ] && pass 'no tracked shell script is stored with CR'

# Everything else under os/ that the image reads literally.
bad=0
while IFS= read -r f; do
  [ -n "$f" ] || continue
  if git show ":$f" 2>/dev/null | head -c 4096 | grep -q $'\r'; then
    fail "$f is stored with CR characters"
    bad=$((bad+1))
  fi
done < <(git ls-files 'os/**/*.path' 'os/**/*.service' 'os/**/*.rules' 'os/**/*.conf' \
  'os/**/*.patch' 'os/**/*.env' 'os/**/*.c' 'os/**/*.txt' 2>/dev/null)
[ "$bad" -eq 0 ] && pass 'no tracked unit, rule, config, patch, env or C file under os/ is stored with CR'

# And confirm git's own eol attribute resolves to lf for a representative file.
if [ -f os/docker/build.sh ]; then
  attr=$(git check-attr eol -- os/docker/build.sh | sed 's/.*: //')
  if [ "$attr" = "lf" ]; then pass 'git check-attr eol=lf for os/docker/build.sh'
  else fail "git check-attr eol for os/docker/build.sh is '$attr', expected 'lf'"; fi
fi

finish
