import { Box } from "@expo/ui/jetpack-compose";
import { alpha, background, clip, fillMaxWidth, padding, Shapes, size } from "@expo/ui/jetpack-compose/modifiers";

import { palette } from "@/theme/material";

/**
 * A bottom sheet's drag handle, for sheets that pass `showDragHandle={false}`.
 * Material's own handle is clickable, and its ripple came out square on the
 * pill; this one only shows where to drag, and the sheet's gesture does the
 * rest. Material's measurements: 32×4, 22 above and 18 below.
 */
export function SheetHandle() {
  return (
    <Box modifiers={[fillMaxWidth(), padding(0, 22, 0, 18)]} contentAlignment="center">
      <Box modifiers={[size(32, 4), clip(Shapes.RoundedCorner(2)), background(palette.onSurfaceVariant), alpha(0.4)]} />
    </Box>
  );
}
