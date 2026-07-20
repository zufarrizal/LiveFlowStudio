import type {IconDefinition} from '@fortawesome/fontawesome-svg-core';
import {
  faBolt, faCommentDots, faHeart, faRightToBracket, faShareNodes, faStar, faTerminal, faUserPlus,
} from '@fortawesome/free-solid-svg-icons';
import type {AudienceType, TriggerType} from '../types';

export type AudienceDefinition = {
  id: AudienceType;
  label: string;
};

export type TriggerDefinition = {
  id: TriggerType;
  label: string;
  editorLabel: string;
  icon?: IconDefinition;
};

export const audienceDefinitions: AudienceDefinition[] = [
  {id: 'everyone', label: 'Everyone'},
  {id: 'follower', label: 'Any Follower'},
  {id: 'subscriber', label: 'Any Subscriber'},
  {id: 'moderator', label: 'Any Moderator'},
  {id: 'top-gifter', label: 'Top Gifter'},
  {id: 'specific-user', label: 'A specific User'},
];

export const triggerDefinitions: TriggerDefinition[] = [
  {id: 'join', label: 'Join', editorLabel: 'Join', icon: faRightToBracket},
  {id: 'first-activity', label: 'First user activity', editorLabel: 'First user activity', icon: faBolt},
  {id: 'share', label: 'Share', editorLabel: 'Share', icon: faShareNodes},
  {id: 'follow', label: 'Follow', editorLabel: 'Follow', icon: faUserPlus},
  {id: 'subscribe', label: 'Subscribe', editorLabel: 'Subscribe', icon: faStar},
  {id: 'likes', label: 'Sending likes (taps)', editorLabel: 'Sending likes (taps)', icon: faHeart},
  {id: 'chat', label: 'Chat (any comment)', editorLabel: 'Chat (any comment)', icon: faCommentDots},
  {id: 'command', label: 'Commenting a command', editorLabel: 'Commenting a command', icon: faTerminal},
  {id: 'gift-minimum', label: 'Gift with min. coins value', editorLabel: 'Sending a gift with min. coins value'},
  {id: 'gift-specific', label: 'Specific gift', editorLabel: 'Sending a specific gift'},
  {id: 'subscriber-emote', label: 'Subscriber emote', editorLabel: 'Sending a subscriber emote'},
  {id: 'fan-sticker', label: 'Fan club sticker', editorLabel: 'Sending a fan club sticker'},
];

export const audienceLabels = Object.fromEntries(
  audienceDefinitions.map(({id, label}) => [id, label]),
) as Record<AudienceType, string>;

export const triggerLabels = Object.fromEntries(
  triggerDefinitions.map(({id, label}) => [id, label]),
) as Record<TriggerType, string>;

export const triggerIcons = triggerDefinitions.reduce<Partial<Record<TriggerType, IconDefinition>>>((icons, definition) => {
  if (definition.icon) icons[definition.id] = definition.icon;
  return icons;
}, {});
