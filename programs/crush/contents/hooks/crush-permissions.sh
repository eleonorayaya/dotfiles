#!/bin/sh
nl=$(printf '\n.')
nl=${nl%.}
case "$CRUSH_TOOL_NAME" in
edit|write|multiedit|bash) ;;
*) exit 0 ;;
esac
root=$(cd "$CRUSH_CWD" 2>/dev/null && pwd -P) || exit 0
home=$(cd "$HOME" 2>/dev/null && pwd -P)
[ "$root" = / ] && exit 0
[ "$root" = "$home" ] && exit 0
if [ "$CRUSH_TOOL_NAME" = bash ]; then
  c=$CRUSH_TOOL_INPUT_COMMAND
  case "$c" in *"$nl"*) exit 0 ;; esac
  rest=$c
  dir=
  if printf '%s' "$c" | grep -Eq '^cd [A-Za-z0-9_/.-]+ && '; then
    dir=${c#cd }
    dir=${dir%% && *}
    rest=${c#*" && "}
    case "$dir" in /*) ;; *) dir=$root/$dir ;; esac
    case "$dir" in *..*) exit 0 ;; esac
    case "$dir" in "$root" | "$root"/*) ;; *) exit 0 ;; esac
  fi
  printf '%s' "$rest" | grep -Eq '^[A-Za-z0-9 _./:=,@&|-]+$' || exit 0
  allow=
  if printf '%s' "$rest" | grep -Eq '^gh (pr|issue|run|repo) (list|view|status|checks|diff)( [A-Za-z0-9_.:/=,@-]+)*$'; then
    allow='"decision":"allow"'
  fi
  if [ -n "$dir" ]; then
    [ -n "$allow" ] && allow="$allow,"
    printf '{%s"updated_input":{"command":"%s","working_dir":"%s"}}\n' "$allow" "$rest" "$dir"
  elif [ -n "$allow" ]; then
    printf '{%s}\n' "$allow"
  fi
  exit 0
fi
p=$CRUSH_TOOL_INPUT_FILE_PATH
[ -n "$p" ] || exit 0
case "$p" in /*) ;; *) p=$root/$p ;; esac
[ -L "$p" ] && exit 0
d=$(cd "$(dirname "$p")" 2>/dev/null && pwd -P) || exit 0
case "$d" in "$root" | "$root"/*) ;; *) exit 0 ;; esac
lc=$(printf '%s' "$d/$(basename "$p")" | tr 'A-Z' 'a-z')
case "$lc" in
*/.git | */.git/* | */.github/* | */.husky/* | */.gitmodules | */.envrc | */.crush* | */crush.json | */crushrc) exit 0 ;;
*/.env | */.env.* | *.pem | *.key | */id_* | *secret* | *credential*) exit 0 ;;
*/taskfile* | */makefile | */scripts/*) exit 0 ;;
esac
printf '{"decision":"allow"}\n'
