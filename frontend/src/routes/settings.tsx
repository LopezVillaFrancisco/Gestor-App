import { useSuspenseQuery } from "@tanstack/react-query";
import { meQuery } from "@/features/auth/api";
import { settingsQuery } from "@/features/settings/api";
import { SettingsView } from "@/features/settings/settings-view";

export function SettingsPage() {
  const { data: me } = useSuspenseQuery(meQuery);
  const { data: s } = useSuspenseQuery(settingsQuery);
  return (
    <SettingsView email={me.email} profile={{ riskProfile: s.riskProfile, horizon: s.horizon }} />
  );
}
