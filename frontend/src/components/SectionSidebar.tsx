import type {ReactNode} from 'react';
import {ChevronRight} from 'lucide-react';

export type SectionSidebarItem = {
  id: string;
  label: string;
  children?: Array<{id: string; label: string}>;
};

type SectionSidebarProps = {
  title: string;
  icon: ReactNode;
  items: SectionSidebarItem[];
  activeItemId: string;
  activeChildId?: string;
  onItemSelect: (item: SectionSidebarItem) => void;
  onChildSelect?: (parent: SectionSidebarItem, child: {id: string; label: string}) => void;
};

export function SectionSidebar({
  title,
  icon,
  items,
  activeItemId,
  activeChildId,
  onItemSelect,
  onChildSelect,
}: SectionSidebarProps) {
  return <aside className="setup-subnav section-sidebar">
    <button className="setup-subnav-title" type="button">
      {icon}
      <span>{title}</span>
      <ChevronRight size={16}/>
    </button>
    <nav>
      {items.map((item) => {
        const active = activeItemId === item.id;
        const expandable = Boolean(item.children?.length);
        return <div className="section-sidebar-group" key={item.id}>
          <button
            aria-expanded={expandable ? active : undefined}
            className={`section-sidebar-item${expandable ? ' expandable' : ''}${active ? ' active' : ''}`}
            onClick={() => onItemSelect(item)}
            type="button"
          >
            <span>{item.label}</span>
            {expandable && <ChevronRight className={active ? 'expanded' : ''} size={16}/>}
          </button>
          {active && item.children && <div className="section-sidebar-children">
            {item.children.map((child) => <button
              className={activeChildId === child.id ? 'active' : ''}
              key={child.id}
              onClick={() => onChildSelect?.(item, child)}
              type="button"
            >
              {child.label}
            </button>)}
          </div>}
        </div>;
      })}
    </nav>
  </aside>;
}
