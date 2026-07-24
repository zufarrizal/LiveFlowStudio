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
  activeItemId: string;
  onGroupSelect?: (group: SectionSidebarGroup) => void;
  onItemSelect: (group: SectionSidebarGroup, item: SectionSidebarItem) => void;
};

export function SectionSidebar({
  groups,
  activeItemId,
  onGroupSelect,
  onItemSelect,
}: SectionSidebarProps) {
  return <aside className="setup-subnav section-sidebar">
    {groups.map((group) => <section className="section-sidebar-category" key={group.id}>
      <button className="setup-subnav-title" onClick={() => onGroupSelect?.(group)} type="button">
        {group.icon}
        <span>{group.title}</span>
        <ChevronRight size={16}/>
      </button>
      <nav>
        {group.items.map((item) => <button
          className={activeItemId === item.id ? 'active' : ''}
          key={item.id}
          onClick={() => onItemSelect(group, item)}
          type="button"
        >
          {item.label}
        </button>)}
      </nav>
    </section>)}
  </aside>;
}
