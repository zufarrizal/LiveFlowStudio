import type {ReactNode} from 'react';
import {ChevronRight} from 'lucide-react';

export type SectionSidebarItem = {
  id: string;
  label: string;
};

export type SectionSidebarGroup = {
  id: string;
  title: string;
  icon: ReactNode;
  items: SectionSidebarItem[];
};

type SectionSidebarProps = {
  groups: SectionSidebarGroup[];
  activeGroupId: string;
  activeItemId: string;
  onGroupSelect?: (group: SectionSidebarGroup) => void;
  onItemSelect: (group: SectionSidebarGroup, item: SectionSidebarItem) => void;
};

export function SectionSidebar({
  groups,
  activeGroupId,
  activeItemId,
  onGroupSelect,
  onItemSelect,
}: SectionSidebarProps) {
  return <aside className="setup-subnav section-sidebar">
    {groups.map((group) => {
      const open = activeGroupId === group.id;
      return <section className="section-sidebar-category" key={group.id}>
        <button aria-expanded={open} className={`setup-subnav-title${open ? ' open' : ''}`} onClick={() => onGroupSelect?.(group)} type="button">
          {group.icon}
          <span>{group.title}</span>
          <ChevronRight size={16}/>
        </button>
        <div aria-hidden={!open} className={`section-sidebar-items${open ? ' open' : ''}`}>
          <nav>
            {group.items.map((item) => <button
              className={activeItemId === item.id ? 'active' : ''}
              key={item.id}
              onClick={() => onItemSelect(group, item)}
              tabIndex={open ? 0 : -1}
              type="button"
            >
              {item.label}
            </button>)}
          </nav>
        </div>
      </section>;
    })}
  </aside>;
}
