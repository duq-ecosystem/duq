export interface TelegramButton {
  setText(text: string): void;
  setParams?(params: { text?: string; color?: string; text_color?: string }): void;
  show(): void;
  hide(): void;
  showProgress?(leaveActive?: boolean): void;
  hideProgress?(): void;
  onClick(cb: () => void): void;
  offClick(cb: () => void): void;
}

export interface TelegramBackButton {
  show(): void;
  hide(): void;
  onClick(cb: () => void): void;
  offClick(cb: () => void): void;
}

export interface TelegramWebApp {
  initData: string;
  ready(): void;
  expand(): void;
  setHeaderColor?(color: string): void;
  setBackgroundColor?(color: string): void;
  MainButton: TelegramButton;
  BackButton: TelegramBackButton;
  showConfirm(message: string, cb: (ok: boolean) => void): void;
  showAlert(message: string): void;
  openLink(url: string): void;
  onEvent(eventType: string, cb: () => void): void;
  offEvent(eventType: string, cb: () => void): void;
}

declare global {
  interface Window {
    Telegram?: {
      WebApp?: TelegramWebApp;
    };
  }
}

export function webApp(): TelegramWebApp | undefined {
  return window.Telegram?.WebApp;
}
