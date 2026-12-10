import {
  Button,
  Card,
  Host,
  LoadingIndicator,
  OutlinedButton,
  Row,
  Text,
  TextButton,
} from "@expo/ui/jetpack-compose";
import { fillMaxWidth, paddingAll } from "@expo/ui/jetpack-compose/modifiers";
import { usePalette } from "@/theme/use-palette";
import type { AppButtonProps, ErrorBannerProps, LoadingProps } from "./ui-types";

export { StatusPill } from "./status-pill";

const FILL = [fillMaxWidth()];
const ROW = [fillMaxWidth(), paddingAll(12)];

const LABEL = { fontSize: 15, fontWeight: "600" } as const;

/**
 * Material 3 loading indicator, so progress reads as the platform's own motion
 * rather than a spinning ring.
 */
export function Loading({ size = 48 }: LoadingProps) {
  const palette = usePalette();
  return (
    <Host style={{ width: size, height: size }}>
      <LoadingIndicator color={palette.primary} />
    </Host>
  );
}

export function AppButton({
  title,
  onPress,
  disabled,
  loading,
  variant = "primary",
}: AppButtonProps) {
  const palette = usePalette();
  const enabled = !disabled && !loading;
  const label = loading ? "Working…" : title;

  return (
    <Host matchContents={{ vertical: true }}>
      {variant === "secondary" ? (
        <OutlinedButton
          modifiers={FILL}
          enabled={enabled}
          onClick={onPress}
          colors={{
            contentColor: palette.primary,
            disabledContentColor: palette.onSurfaceVariant,
          }}
        >
          <Text style={LABEL}>{label}</Text>
        </OutlinedButton>
      ) : (
        <Button
          modifiers={FILL}
          enabled={enabled}
          onClick={onPress}
          colors={
            variant === "danger"
              ? {
                  containerColor: palette.errorContainer,
                  contentColor: palette.onErrorContainer,
                  disabledContainerColor: palette.surfaceContainerHigh,
                  disabledContentColor: palette.onSurfaceVariant,
                }
              : {
                  containerColor: palette.primary,
                  contentColor: palette.onPrimary,
                  disabledContainerColor: palette.surfaceContainerHigh,
                  disabledContentColor: palette.onSurfaceVariant,
                }
          }
        >
          <Text style={LABEL}>{label}</Text>
        </Button>
      )}
    </Host>
  );
}

export function ErrorBanner({ message, onRetry }: ErrorBannerProps) {
  const palette = usePalette();
  return (
    <Host matchContents={{ vertical: true }} style={{ marginBottom: 12 }}>
      <Card modifiers={FILL} colors={{ containerColor: palette.errorContainer }}>
        <Row
          modifiers={ROW}
          verticalAlignment="center"
          horizontalArrangement="spaceBetween"
        >
          <Text color={palette.onErrorContainer} style={{ fontSize: 13 }}>
            {message}
          </Text>
          {onRetry ? (
            <TextButton onClick={onRetry} colors={{ contentColor: palette.onErrorContainer }}>
              <Text style={{ fontSize: 13, fontWeight: "600" }}>Retry</Text>
            </TextButton>
          ) : null}
        </Row>
      </Card>
    </Host>
  );
}
