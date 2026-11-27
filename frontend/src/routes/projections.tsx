import { useSuspenseQuery } from "@tanstack/react-query";
import { projectionsQuery } from "@/features/projections/api";
import { ProjectionsView } from "@/features/projections/components/projections-view";

export function ProjectionsPage() {
  const { data: start } = useSuspenseQuery(projectionsQuery);
  return <ProjectionsView start={start} />;
}
