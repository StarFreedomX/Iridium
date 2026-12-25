package imgutil

// ScreenCheckBody prints IPO_STATE:screen_off, IPO_STATE:secure, IPO_LOCKED:secure,
// IPO_LOCKED:1, IPO_FRONT_PKG, IPO_FOCUS_WIN, and IPO_CUR_SIZE. It reads both
// dumpsys window windows and displays (Android 14 places focus/app in displays) and
// matches only real Window #N block headers so property lines never clobber the active
// block; any visible on-screen window carrying FLAG_SECURE triggers SECURE even when unfocused.
const ScreenCheckBody = `
wake=$(dumpsys power 2>/dev/null | grep -m1 'mWakefulness=' | sed 's/.*mWakefulness=//; s/[^A-Za-z].*//')
if [ -n "$wake" ] && [ "$wake" != "Awake" ]; then echo "IPO_STATE:screen_off"; else
{ dumpsys window windows 2>/dev/null; printf '\n__IPO_DISPLAYS__\n'; dumpsys window displays 2>/dev/null; printf '\n__IPO_POLICY__\n'; dumpsys window policy 2>/dev/null; } | awk '
  function flush() { if (cur != "" && (vis || (!saw_vis && surf)) && sec) any_sec=1; cur=""; vis=0; saw_vis=0; surf=0; sec=0 }
  function win_tok(l, s) { if (match(l, /Window\{[^ }]+/)) { s=substr(l, RSTART+7, RLENGTH-7); if (s!="null") return s } return "" }
  function pkg_of(l) { if (match(l, /[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+[\/]/)) return substr(l, RSTART, RLENGTH-1); return "" }
  /^__IPO_DISPLAYS__$/ { flush(); sect=1; next }
  /^__IPO_POLICY__$/ { flush(); sect=2; next }
  sect==0 && /^[[:space:]]*Window #[0-9]+ Window\{/ { flush(); cur=$0; next }
  sect==0 && cur!="" && /isOnScreen=|isVisible=/ { saw_vis=1; if ($0~/isOnScreen=true/ || $0~/isVisible=true/) vis=1 }
  sect==0 && cur!="" && /mHasSurface=true/ { surf=1 }
  sect==0 && cur!="" && (/fl=.*SECURE/ || /FLAG_SECURE/) { sec=1 }
  (sect==0 || sect==1) && /mCurrentFocus=Window\{/ { t=win_tok($0); if (t!="") fwin=t; p=pkg_of($0); if (p!="") fpkg=p }
  (sect==0 || sect==1) && /mFocusedApp=ActivityRecord\{/ { p=pkg_of($0); if (p!="") apkg=p }
  sect==1 && csize=="" && /cur=[0-9]+x[0-9]+/ { if (match($0, /cur=[0-9]+x[0-9]+/)) csize=substr($0, RSTART+4, RLENGTH-4) }
  sect==2 && /mShowingLockscreen=true|mDreamingLockscreen=true|isStatusBarKeyguard=true|isKeyguardShowing=true/ { lock=1 }
  sect==2 && /KeyguardStateMonitor|KeyguardServiceDelegate/ { inkg=1; next }
  sect==2 && inkg && /^[[:space:]]{0,4}[^[:space:]]/ { inkg=0 }
  sect==2 && inkg && /showing=true/ { lock=1 }
  sect==2 && inkg && /secure=true/ { lsec=1 }
  END {
    flush()
    if (any_sec) print "IPO_STATE:secure"
    else if (lock) print (lsec ? "IPO_LOCKED:secure" : "IPO_LOCKED:1")
    pkg=(apkg!="" ? apkg : fpkg)
    if (pkg!="") print "IPO_FRONT_PKG:" pkg
    if (fwin!="") print "IPO_FOCUS_WIN:" fwin
    if (csize!="") print "IPO_CUR_SIZE:" csize
  }
'
fi`
