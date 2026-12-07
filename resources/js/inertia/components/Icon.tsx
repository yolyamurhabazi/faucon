import type { SVGProps } from 'react';

export type IconName = 'chart' | 'eye' | 'video' | 'timer' | 'send' | 'heart' | 'message' | 'share' | 'bookmark' | 'repeat' | 'folder' | 'briefcase' | 'user' | 'search' | 'more' | 'check' | 'close' | 'award' | 'lamp' | 'support' | 'copy' | 'flag' | 'hide' | 'block' | 'edit' | 'trash' | 'maximize' | 'minimize' | 'add' | 'back' | 'info' | 'bell' | 'archive' | 'users' | 'chevron';

const paths: Record<IconName, string[]> = {
    chart: ['M3 22h18M5.6 8.38H4c-.55 0-1 .45-1 1V18c0 .55.45 1 1 1h1.6c.55 0 1-.45 1-1V9.38c0-.55-.45-1-1-1zM12.8 5.19h-1.6c-.55 0-1 .45-1 1V18c0 .55.45 1 1 1h1.6c.55 0 1-.45 1-1V6.19c0-.55-.45-1-1-1zM20 2h-1.6c-.55 0-1 .45-1 1v15c0 .55.45 1 1 1H20c.55 0 1-.45 1-1V3c0-.55-.45-1-1-1z'],
    eye: ['M15.58 12c0 1.98-1.6 3.58-3.58 3.58S8.42 13.98 8.42 12s1.6-3.58 3.58-3.58 3.58 1.6 3.58 3.58z', 'M12 20.27c3.53 0 6.82-2.08 9.11-5.68.9-1.41.9-3.78 0-5.19-2.29-3.6-5.58-5.68-9.11-5.68-3.53 0-6.82 2.08-9.11 5.68-.9 1.41-.9 3.78 0 5.19 2.29 3.6 5.58 5.68 9.11 5.68z'],
    video: ['M22 15V9c0-5-2-7-7-7H9C4 2 2 4 2 9v6c0 5 2 7 7 7h6c5 0 7-2 7-7zM2.52 7.11h18.96M8.52 2.11v4.86M15.48 2.11v4.41', 'M9.75 14.45v-1.2c0-1.54 1.09-2.17 2.42-1.4l1.04.6 1.04.6c1.33.77 1.33 2.03 0 2.8l-1.04.6-1.04.6c-1.33.77-2.42.14-2.42-1.4v-1.2z'],
    timer: ['M20.75 13.25c0 4.83-3.92 8.75-8.75 8.75s-8.75-3.92-8.75-8.75S7.17 4.5 12 4.5s8.75 3.92 8.75 8.75zM12 8v5', 'M9 2h6'],
    send: ['M22 2 11 13', 'M22 2 15 22l-4-9-9-4 20-7z'],
    heart: ['M20.84 4.61a5.5 5.5 0 0 0-7.78 0L12 5.67l-1.06-1.06a5.5 5.5 0 0 0-7.78 7.78L12 21.23l8.84-8.84a5.5 5.5 0 0 0 0-7.78z'],
    message: ['M21 15a4 4 0 0 1-4 4H8l-5 3V7a4 4 0 0 1 4-4h10a4 4 0 0 1 4 4v8z'],
    share: ['M18 8a3 3 0 1 0-2.83-4M6 15a3 3 0 1 0 0 6 3 3 0 0 0 0-6zM18 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6z', 'm8.59 16.51 6.83-3.02M15.41 10.51 8.59 7.49'],
    bookmark: ['M19 21l-7-5-7 5V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2v16z'],
    repeat: ['M17 1l4 4-4 4M3 11V9a4 4 0 0 1 4-4h14M7 23l-4-4 4-4M21 13v2a4 4 0 0 1-4 4H3'],
    folder: ['M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2v11z'],
    briefcase: ['M16 21V5a2 2 0 0 0-2-2h-4a2 2 0 0 0-2 2v16M3 8h18v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8zM8 8h8'],
    user: ['M20 21a8 8 0 0 0-16 0M12 13a5 5 0 1 0 0-10 5 5 0 0 0 0 10z'],
    search: ['M11 19a8 8 0 1 0 0-16 8 8 0 0 0 0 16zM21 21l-4.35-4.35'],
    more: ['M12 13a1 1 0 1 0 0-2 1 1 0 0 0 0 2zM19 13a1 1 0 1 0 0-2 1 1 0 0 0 0 2zM5 13a1 1 0 1 0 0-2 1 1 0 0 0 0 2z'],
    check: ['M20 6 9 17l-5-5'],
    close: ['M18 6 6 18M6 6l12 12'],
    award: ['M12 15a6 6 0 1 0 0-12 6 6 0 0 0 0 12zM8.5 14.5 7 22l5-3 5 3-1.5-7.5'],
    lamp: ['M9 18h6M10 22h4M8.2 14.5A6 6 0 1 1 15.8 14.5c-.8.65-1.3 1.48-1.3 2.5h-5c0-1.02-.5-1.85-1.3-2.5z'],
    support: ['M12 21s-8-4.35-8-11a4 4 0 0 1 7-2.65L12 8.5l1-1.15A4 4 0 0 1 20 10c0 6.65-8 11-8 11zM8 11h8M12 7v8'],
    copy: ['M8 8h11a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2V10a2 2 0 0 1 2-2zM16 8V5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h1'],
    flag: ['M5 22V4M5 5h10l-1.5 3L15 11H5'],
    hide: ['M3 3l18 18M10.6 10.7A2 2 0 0 0 13.3 13.4M9.9 4.2A10.5 10.5 0 0 1 12 4c4.5 0 8 4 9 8a14 14 0 0 1-2.2 4.4M6.2 6.2A13.3 13.3 0 0 0 3 12c1 4 4.5 8 9 8a10 10 0 0 0 3.1-.5'],
    block: ['M18.4 5.6A9 9 0 1 0 5.6 18.4M5.6 5.6l12.8 12.8'],
    edit: ['M12 20h9M16.5 3.5a2.1 2.1 0 0 1 3 3L8 18l-4 1 1-4L16.5 3.5z'],
    trash: ['M3 6h18M8 6V4h8v2M19 6l-1 15H6L5 6M10 11v6M14 11v6'],
    maximize: ['M8 3H3v5M16 3h5v5M8 21H3v-5M16 21h5v-5'],
    minimize: ['M8 8H3V3M16 8h5V3M8 16H3v5M16 16h5v5'],
    add: ['M12 5v14M5 12h14'],
    back: ['M19 12H5M12 19l-7-7 7-7'],
    info: ['M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20zM12 10v6M12 7h.01'],
    bell: ['M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9M10 21h4'],
    archive: ['M3 6h18M5 6v14h14V6M9 10h6M4 3h16v3H4z'],
    users: ['M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8M22 21v-2a4 4 0 0 0-3-3.87M16 3.13a4 4 0 0 1 0 7.75'],
    chevron: ['M9 18l6-6-6-6'],
};

interface IconProps extends Omit<SVGProps<SVGSVGElement>, 'name'> {
    name: IconName;
    label?: string;
}

export function Icon({ name, label, ...props }: IconProps) {
    return (
        <svg
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.5"
            strokeLinecap="round"
            strokeLinejoin="round"
            aria-hidden={label ? undefined : true}
            aria-label={label}
            role={label ? 'img' : undefined}
            {...props}
        >
            {paths[name].map((path) => <path d={path} key={path} />)}
        </svg>
    );
}
