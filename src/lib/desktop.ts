import { Call, Events, Window } from "@wailsio/runtime";

export function call<T>(method: string, ...args: unknown[]): Promise<T> {
  return Call.ByName(`main.Service.${method}`, ...args);
}

export function listen(event: string, callback: () => void): () => void {
  return Events.On(event, callback);
}

export const desktopWindow = Window;
