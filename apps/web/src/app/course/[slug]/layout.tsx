import type { ReactNode } from "react";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { getCourseCatalog } from "@/lib/learning-api";

export default async function CourseLayout({ children }: Readonly<{ children: ReactNode }>) {
  const catalog = await getCourseCatalog({ sort: "newest", per_page: "4" });
  const railItems = catalog.courses.slice(0, 4).map((course) => ({ href: `/course/${course.slug}`, title: course.title, meta: course.teacher.display_name }));
  return <>
    <link rel="stylesheet" href="/assets/design_1/css/parts/show_course.min.css" />
    <DiscoveryShell activeModule="courses" railIcon="book-1" railItems={railItems} railTitle="Cours associés" searchAction="/classes" searchPlaceholder="Rechercher un cours">{children}</DiscoveryShell>
  </>;
}
