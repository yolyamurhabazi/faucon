import type { CSSProperties } from "react";

export type IconName =
  | "add-square"
  | "add"
  | "archive-book"
  | "award"
  | "arrow-right-1"
  | "arrow-right-3"
  | "arrow-right"
  | "arrow-left"
  | "arrow-down"
  | "arrow-up"
  | "book-1"
  | "briefcase"
  | "brush-2"
  | "bookmark"
  | "building-4"
  | "calendar"
  | "calendar-edit"
  | "calendar-tick"
	| "call"
  | "clock-1"
  | "category-2"
  | "close-circle"
  | "document"
  | "document-download"
  | "document-upload"
	| "danger"
  | "edit-2"
  | "eye"
  | "folder-open"
  | "flag"
  | "gallery"
  | "global"
  | "hierarchy"
  | "heart"
  | "home-2"
  | "key"
  | "link-21"
  | "login-1"
  | "location"
  | "magic-star"
  | "medal"
  | "menu-1"
  | "message-text"
  | "message"
  | "message-question"
  | "message-notif"
  | "messages"
  | "message-search"
  | "moon"
  | "minus"
  | "more"
  | "note-2"
  | "notification"
  | "people"
  | "profile-2user"
  | "profile-circle"
  | "search-normal"
  | "search-status"
  | "setting"
  | "send-2"
  | "share"
  | "shield-tick"
  | "shield-security"
  | "shopping-bag"
  | "shopping-cart"
  | "trash"
  | "card"
  | "tick-circle"
  | "sidebar-right"
  | "sms"
  | "star-1"
  | "status-up"
  | "sun-1"
  | "task-square"
  | "teacher"
  | "ticket"
  | "user-add"
  | "video-play"
  | "video"
  | "eye-slash"
  | "refresh-2"
  | "repeat"
  | "receipt-item"
  | "like-1"
  | "document-copy"
  | "discount-shape"
  | "archive"
  | "volume-slash"
  | "add-circle";

interface IconProps {
  name: IconName;
  size?: number;
  className?: string;
}

export function Icon({ name, size = 20, className = "" }: IconProps) {
  const assetName = name === "calendar-edit" ? "edit-2" : name === "video" ? "video-play" : name === "hierarchy" ? "category-2" : name === "add-circle" ? "add-square" : name;
  const style = {
    "--lms-icon-url": `url('/assets/iconsax/linear/lin-${assetName}.svg')`,
    width: `${size}px`,
    height: `${size}px`,
  } as CSSProperties;

  return <span aria-hidden="true" className={`lms-icon ${className}`.trim()} style={style} />;
}
