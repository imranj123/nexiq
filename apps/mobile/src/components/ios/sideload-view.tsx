import {
  Button,
  ContentUnavailableView,
  ProgressView,
  Text,
  VStack,
} from "@expo/ui/swift-ui";
import {
  buttonStyle,
  controlSize,
  disabled as disabledModifier,
  font,
  frame,
  padding,
  tint,
} from "@expo/ui/swift-ui/modifiers";
import { usePalette } from "@/theme/use-palette";
import { M3Field } from "@/components/m3/fields";
import { formatStorage } from "@/components/device-format";
import type { SideloadViewProps } from "../sideload-view-types";
import {
  Card,
  CardCaption,
  CardPage,
  CardTitle,
  OsMark,
  CardRow,
} from "./surfaces";
import { FILL } from "./shared";

const PHASES: Record<string, string> = {
  verifying: "Checking the update",
  installing: "Installing",
  reboot_pending: "Restarting",
};

export function SideloadView(props: SideloadViewProps) {
  const palette = usePalette();
  const version = props.release?.version ?? "the update";
  const size = props.release
    ? formatStorage(Math.round(props.release.size / (1024 * 1024)))
    : "";
  const sending = props.release?.size
    ? props.sent / props.release.size
    : undefined;
  return (
    <CardPage
      title="Update from this phone"
      subtitle={
        props.release
          ? `${version} · ${size}`
          : "For a screen that can't reach the cloud"
      }
      snackbar={{
        message: props.error,
        actionLabel: props.step === "fetch" ? "Retry" : undefined,
        onAction: props.step === "fetch" ? props.onRetryFetch : undefined,
        onDismiss: props.onClearError,
      }}
    >
      <Card spacing={12}>
        <CardRow>
          <OsMark />
          <VStack
            alignment="leading"
            spacing={2}
            modifiers={[frame({ maxWidth: FILL, alignment: "leading" })]}
          >
            <CardTitle>{`NEXIQ OS ${version}`}</CardTitle>
            <CardCaption>{size || "Carried from this phone"}</CardCaption>
          </VStack>
        </CardRow>
      </Card>

      {props.step === "fetch" ? (
        props.busy ? (
          <VStack spacing={12} modifiers={[padding({ top: 24 })]}>
            <ProgressView modifiers={[tint(palette.primary)]} />
            <CardCaption>{`Downloading ${version} to this phone…`}</CardCaption>
          </VStack>
        ) : (
          <>
            <ContentUnavailableView
              title="The Update Isn't on This Phone Yet"
              systemImage="arrow.down.circle"
              description="Stay online while it downloads, then go to the screen."
            />
            <Button
              label="Download"
              onPress={props.onRetryFetch}
              modifiers={[
                buttonStyle("borderedProminent"),
                controlSize("large"),
                frame({ maxWidth: FILL }),
              ]}
            />
          </>
        )
      ) : null}

      {props.step === "connect" ? (
        <>
          <Card spacing={12}>
            <CardTitle>{`${version} is on this phone`}</CardTitle>
            <CardCaption>
              At the screen, open its settings and choose Set Up Wi-Fi Again. It
              shows a network, a password and a PIN.
            </CardCaption>
            {props.canJoin ? (
              <>
                <M3Field
                  label="Network (NEXIQ-…)"
                  initialValue={props.link.ssid}
                  onChangeText={(ssid) => props.setLink({ ssid })}
                />
                <M3Field
                  label="Password"
                  initialValue={props.link.psk}
                  keyboard="password"
                  secure
                  onChangeText={(psk) => props.setLink({ psk })}
                />
              </>
            ) : (
              <CardCaption>
                {"Join the screen's network in Settings, then come back here."}
              </CardCaption>
            )}
            <M3Field
              label="PIN"
              initialValue={props.link.pin}
              keyboard="number"
              onChangeText={(pin) => props.setLink({ pin: pin.trim() })}
              onSubmit={props.onStart}
            />
            <M3Field
              label="Service PIN (OS 1, optional when online)"
              initialValue={props.servicePIN}
              keyboard="number"
              secure
              onChangeText={props.onServicePIN}
            />
          </Card>
          <Button
            label="Send update"
            onPress={props.onStart}
            modifiers={[
              buttonStyle("borderedProminent"),
              controlSize("large"),
              frame({ maxWidth: FILL }),
              disabledModifier(props.busy || !props.link.pin),
            ]}
          />
        </>
      ) : null}

      {props.step === "sending" ? (
        <Card spacing={12}>
          <CardTitle>{`Sending ${version}`}</CardTitle>
          <ProgressView value={sending} modifiers={[tint(palette.primary)]} />
          <CardCaption>
            Keep the phone near the screen. If the connection drops, it carries
            on from where it stopped.
          </CardCaption>
          <Button
            label="Stop"
            onPress={props.onCancel}
            modifiers={[
              buttonStyle("bordered"),
              controlSize("large"),
              frame({ maxWidth: FILL }),
            ]}
          />
        </Card>
      ) : null}

      {props.step === "installing" ? (
        <VStack spacing={12} modifiers={[padding({ top: 24 })]}>
          <ProgressView modifiers={[tint(palette.primary)]} />
          <Text modifiers={[font({ textStyle: "subheadline" })]}>
            {PHASES[props.phase] ?? "Installing"}
          </Text>
        </VStack>
      ) : null}

      {props.step === "done" ? (
        <>
          <ContentUnavailableView
            title="The Screen Is Restarting"
            systemImage="arrow.triangle.2.circlepath"
            description={`It starts ${version} and reconnects. If it doesn't start properly, it goes back to the version it had.`}
          />
          <Button
            label="Done"
            onPress={props.onBack}
            modifiers={[
              buttonStyle("borderedProminent"),
              controlSize("large"),
              frame({ maxWidth: FILL }),
            ]}
          />
        </>
      ) : null}
    </CardPage>
  );
}
