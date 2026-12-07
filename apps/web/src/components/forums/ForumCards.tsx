import type { Route } from "next";
import Link from "next/link";

import { Icon } from "@/components/theme/Icon";
import { formatForumDate, forumPlainText } from "@/lib/forum-format";
import type { Forum, ForumPagination, ForumTopic } from "@/lib/forum-types";

export function ForumCard({ forum }: { forum: Forum }) {
  return <article className="forum-native-card bg-white rounded-20">
    <Link className="forum-native-card__main" href={forum.canonical_path as Route}>
      <span className="forum-native-card__icon"><Icon name="messages" size={28} /></span>
      <span className="forum-native-card__body"><strong>{forum.title}</strong>{forum.description ? <span>{forumPlainText(forum.description)}</span> : <span>Rejoignez les échanges de cette communauté.</span>}</span>
      <span className="forum-native-card__metrics"><small><Icon name="message-text" size={15} />{forum.metrics.topics} discussion{forum.metrics.topics > 1 ? "s" : ""}</small><small><Icon name="messages" size={15} />{forum.metrics.posts} réponse{forum.metrics.posts > 1 ? "s" : ""}</small></span>
      <Icon className="forum-native-card__arrow" name="arrow-right-3" size={20} />
    </Link>
    {forum.subforums?.length ? <div className="forum-native-card__children">{forum.subforums.map((child) => <Link href={child.canonical_path as Route} key={child.public_id}><Icon name="message" size={16} /><span>{child.title}</span><small>{child.metrics.topics}</small></Link>)}</div> : null}
  </article>;
}

export function ForumTopicCard({ topic }: { topic: ForumTopic }) {
  return <Link className="forum-topic-card bg-white rounded-20" href={topic.canonical_path as Route}>
    <span className="forum-topic-card__avatar"><Icon name="profile-circle" size={25} /></span>
    <span className="forum-topic-card__body">
      <span className="forum-topic-card__meta">{topic.pinned ? <b><Icon name="bookmark" size={14} />Épinglée</b> : null}<span>{topic.forum.title}</span><span>·</span><span>{formatForumDate(topic.updated_at)}</span></span>
      <strong>{topic.title}</strong>
      <span className="forum-topic-card__summary">{forumPlainText(topic.description)}</span>
      <span className="forum-topic-card__author">Par {topic.author.display_name}</span>
    </span>
    <span className="forum-topic-card__metrics"><small><Icon name="message-text" size={16} />{topic.metrics.posts}</small><small><Icon name="heart" size={16} />{topic.metrics.likes}</small><small><Icon name="eye" size={16} />{topic.metrics.views}</small></span>
    <Icon className="forum-topic-card__arrow" name="arrow-right-3" size={18} />
  </Link>;
}

export function ForumPaginationLinks({ pagination, basePath, parameters }: { pagination: ForumPagination; basePath: string; parameters: URLSearchParams }) {
  if (pagination.last_page <= 1) return null;
  const hrefFor = (page: number) => { const next = new URLSearchParams(parameters); next.set("page", String(page)); next.delete("locale"); next.delete("per_page"); return `${basePath}?${next}` as Route; };
  return <nav aria-label="Pagination des forums" className="forum-pagination">
    {pagination.current_page > 1 ? <Link aria-label="Page précédente" href={hrefFor(pagination.current_page - 1)}><Icon name="arrow-left" size={18} /></Link> : <span aria-disabled="true"><Icon name="arrow-left" size={18} /></span>}
    <strong>Page {pagination.current_page} sur {pagination.last_page}</strong>
    {pagination.current_page < pagination.last_page ? <Link aria-label="Page suivante" href={hrefFor(pagination.current_page + 1)}><Icon name="arrow-right" size={18} /></Link> : <span aria-disabled="true"><Icon name="arrow-right" size={18} /></span>}
  </nav>;
}
