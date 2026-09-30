export interface AppButtonProps {
  title: string;
  onPress: () => void;
  disabled?: boolean;
  loading?: boolean;
  variant?: "primary" | "secondary" | "danger";
}

export interface ErrorBannerProps {
  message: string;
  onRetry?: () => void;
}

export interface LoadingProps {
  /** Indicator box size in dp. */
  size?: number;
}
