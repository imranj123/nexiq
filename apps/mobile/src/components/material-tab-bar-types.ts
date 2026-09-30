import type { Tabs } from "expo-router";
import type { ComponentProps } from "react";

/**
 * Props React Navigation hands to a custom `tabBar`. Derived from `Tabs` itself
 * because expo-router vendors React Navigation rather than exposing it.
 */
export type TabBarProps = Parameters<
  NonNullable<ComponentProps<typeof Tabs>["tabBar"]>
>[0];
