import { useEffect, useState } from "react";
import { AccessibilityInfo } from "react-native";

/** Conservative first frame; follow system changes without remounting navigation. */
export function useAccessibilityPreferences() {
  const [reducedMotion, setReducedMotion] = useState(true);
  const [reducedTransparency, setReducedTransparency] = useState(true);
  useEffect(() => {
    let mounted = true;
    let motionChanged = false;
    let transparencyChanged = false;
    const motion = AccessibilityInfo.addEventListener("reduceMotionChanged", value => { motionChanged = true; setReducedMotion(value); });
    const transparency = AccessibilityInfo.addEventListener("reduceTransparencyChanged", value => { transparencyChanged = true; setReducedTransparency(value); });
    void AccessibilityInfo.isReduceMotionEnabled().then(value => { if (mounted && !motionChanged) setReducedMotion(value); }).catch(() => {});
    void AccessibilityInfo.isReduceTransparencyEnabled().then(value => { if (mounted && !transparencyChanged) setReducedTransparency(value); }).catch(() => {});
    return () => { mounted = false; motion.remove(); transparency.remove(); };
  }, []);
  return { reducedMotion, reducedTransparency };
}
