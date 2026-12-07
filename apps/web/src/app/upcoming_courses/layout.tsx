import type { ReactNode } from "react";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { getUpcomingCatalog } from "@/lib/upcoming-api";

export default async function UpcomingCoursesLayout({ children }: Readonly<{ children: ReactNode }>) {
  const catalog = await getUpcomingCatalog({ sort: "publish_soon", per_page: "4" });
  const railItems = catalog.courses.slice(0, 4).map((course) => ({
    href: `/upcoming_courses/${course.slug}`,
    title: course.title,
    meta: course.publish_at ? formatDate(course.publish_at) : course.teacher.display_name,
  }));

  return <>
    <link rel="stylesheet" href="/assets/design_1/css/parts/courses_lists.min.css" />
    <link rel="stylesheet" href="/assets/design_1/css/parts/upcoming_course_cards/grid_card_1.min.css" />
    <link rel="stylesheet" href="/assets/design_1/css/parts/show_course.min.css" />
    <DiscoveryShell activeModule="upcoming" railIcon="calendar-tick" railItems={railItems} railTitle="Prochains lancements" searchAction="/upcoming_courses" searchPlaceholder="Rechercher un cours à venir">
      {children}
    </DiscoveryShell>
  </>;
}

function formatDate(value: string) {
  return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value));
}
