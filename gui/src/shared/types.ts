export type CheckoutKind = 'chat' | 'project';
export type CheckoutTarget = { kind: 'chat'; item: SheepConversation } | { kind: 'project'; item: SheepProject };
export type CheckoutAction = { target: CheckoutTarget; action: string; harness?: SheepHarness };
export type AnchorRect = { left: number; top: number; right: number; bottom: number; width: number; height: number };
export type DesktopTab = { key: string; title: string; harness: SheepHarness; terminalId?: string; running: boolean; project?: string; error?: string };
