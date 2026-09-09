export namespace domain {
	
	export class Action {
	    id: string;
	    name: string;
	    description: string;
	    enabled: boolean;
	    effects: string[];
	    disabledEffects?: string[];
	    screen: number;
	    duration: number;
	    volume: number;
	    globalCooldown: number;
	    userCooldown: number;
	    fade: boolean;
	    repeatGiftCombo: boolean;
	    repeatGiftComboDelay: boolean;
	    skipOnNext: boolean;
	    effectSettings?: Record<string, any>;
	    // Go type: time
	    createdAt: any;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Action(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.enabled = source["enabled"];
	        this.effects = source["effects"];
	        this.disabledEffects = source["disabledEffects"];
	        this.screen = source["screen"];
	        this.duration = source["duration"];
	        this.volume = source["volume"];
	        this.globalCooldown = source["globalCooldown"];
	        this.userCooldown = source["userCooldown"];
	        this.fade = source["fade"];
	        this.repeatGiftCombo = source["repeatGiftCombo"];
	        this.repeatGiftComboDelay = source["repeatGiftComboDelay"];
	        this.skipOnNext = source["skipOnNext"];
	        this.effectSettings = source["effectSettings"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ActionEffectExecutionItem {
	    jobId: string;
	    effectIndex: number;
	    effect: string;
	    label: string;
	    status: string;
	    target: string;
	    detail: string;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new ActionEffectExecutionItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.jobId = source["jobId"];
	        this.effectIndex = source["effectIndex"];
	        this.effect = source["effect"];
	        this.label = source["label"];
	        this.status = source["status"];
	        this.target = source["target"];
	        this.detail = source["detail"];
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ActionExecutionItem {
	    jobId: string;
	    actionId: string;
	    actionName: string;
	    status: string;
	    target: string;
	    detail: string;
	    effectTypes: string[];
	    // Go type: time
	    createdAt: any;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new ActionExecutionItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.jobId = source["jobId"];
	        this.actionId = source["actionId"];
	        this.actionName = source["actionName"];
	        this.status = source["status"];
	        this.target = source["target"];
	        this.detail = source["detail"];
	        this.effectTypes = source["effectTypes"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ActionExecutionRecord {
	    execution: ActionExecutionItem;
	    effects: ActionEffectExecutionItem[];
	
	    static createFrom(source: any = {}) {
	        return new ActionExecutionRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.execution = this.convertValues(source["execution"], ActionExecutionItem);
	        this.effects = this.convertValues(source["effects"], ActionEffectExecutionItem);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ActionPreset {
	    id: string;
	    name: string;
	    active: boolean;
	    actionsEnabled: boolean;
	    repeatGiftComboDelay: boolean;
	    actionCount: number;
	    eventCount: number;
	    // Go type: time
	    createdAt: any;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new ActionPreset(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.active = source["active"];
	        this.actionsEnabled = source["actionsEnabled"];
	        this.repeatGiftComboDelay = source["repeatGiftComboDelay"];
	        this.actionCount = source["actionCount"];
	        this.eventCount = source["eventCount"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ConnectionTestResult {
	    service: string;
	    success: boolean;
	    message: string;
	    latencyMs: number;
	
	    static createFrom(source: any = {}) {
	        return new ConnectionTestResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.service = source["service"];
	        this.success = source["success"];
	        this.message = source["message"];
	        this.latencyMs = source["latencyMs"];
	    }
	}
	export class EventListBoxSettings {
	    presetId: string;
	    hiddenEventIds: string[];
	    itemsPerRow: number;
	    darkBackground: boolean;
	    hideBoxes: boolean;
	    hideText: boolean;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new EventListBoxSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.presetId = source["presetId"];
	        this.hiddenEventIds = source["hiddenEventIds"];
	        this.itemsPerRow = source["itemsPerRow"];
	        this.darkBackground = source["darkBackground"];
	        this.hideBoxes = source["hideBoxes"];
	        this.hideText = source["hideText"];
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class EventRule {
	    id: string;
	    active: boolean;
	    audience: string;
	    audienceValue: string;
	    trigger: string;
	    condition: string;
	    allActionIds: string[];
	    randomActionIds: string[];
	    teamLevel: number;
	    priority: number;
	    // Go type: time
	    createdAt: any;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new EventRule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.active = source["active"];
	        this.audience = source["audience"];
	        this.audienceValue = source["audienceValue"];
	        this.trigger = source["trigger"];
	        this.condition = source["condition"];
	        this.allActionIds = source["allActionIds"];
	        this.randomActionIds = source["randomActionIds"];
	        this.teamLevel = source["teamLevel"];
	        this.priority = source["priority"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class GoalAppearance {
	    font: string;
	    fontSize: number;
	    lineSpacing: number;
	    letterSpacing: number;
	    variation: string;
	    backgroundColor: string;
	    fontColor: string;
	    percentageColor: string;
	    progressColor: string;
	    remainingColor: string;
	    showTitle: boolean;
	    parallelogram: boolean;
	
	    static createFrom(source: any = {}) {
	        return new GoalAppearance(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.font = source["font"];
	        this.fontSize = source["fontSize"];
	        this.lineSpacing = source["lineSpacing"];
	        this.letterSpacing = source["letterSpacing"];
	        this.variation = source["variation"];
	        this.backgroundColor = source["backgroundColor"];
	        this.fontColor = source["fontColor"];
	        this.percentageColor = source["percentageColor"];
	        this.progressColor = source["progressColor"];
	        this.remainingColor = source["remainingColor"];
	        this.showTitle = source["showTitle"];
	        this.parallelogram = source["parallelogram"];
	    }
	}
	export class GoalOverlay {
	    presetId: string;
	    metric: string;
	    label: string;
	    unit: string;
	    title: string;
	    current: number;
	    target: number;
	    initialTarget: number;
	    active: boolean;
	    whenReached: string;
	    increaseBy: number;
	    actionId: string;
	    style: number;
	    appearance: GoalAppearance;
	    hidden: boolean;
	    url: string;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new GoalOverlay(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.presetId = source["presetId"];
	        this.metric = source["metric"];
	        this.label = source["label"];
	        this.unit = source["unit"];
	        this.title = source["title"];
	        this.current = source["current"];
	        this.target = source["target"];
	        this.initialTarget = source["initialTarget"];
	        this.active = source["active"];
	        this.whenReached = source["whenReached"];
	        this.increaseBy = source["increaseBy"];
	        this.actionId = source["actionId"];
	        this.style = source["style"];
	        this.appearance = this.convertValues(source["appearance"], GoalAppearance);
	        this.hidden = source["hidden"];
	        this.url = source["url"];
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class GoalSettings {
	    presetId: string;
	    resetCustomOnConnect: boolean;
	    pollMode: boolean;
	
	    static createFrom(source: any = {}) {
	        return new GoalSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.presetId = source["presetId"];
	        this.resetCustomOnConnect = source["resetCustomOnConnect"];
	        this.pollMode = source["pollMode"];
	    }
	}
	export class GoalPresetSnapshot {
	    presetId: string;
	    goals: GoalOverlay[];
	    settings: GoalSettings;
	    actions: Action[];
	
	    static createFrom(source: any = {}) {
	        return new GoalPresetSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.presetId = source["presetId"];
	        this.goals = this.convertValues(source["goals"], GoalOverlay);
	        this.settings = this.convertValues(source["settings"], GoalSettings);
	        this.actions = this.convertValues(source["actions"], Action);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class ImportPreview {
	    path: string;
	    fileName: string;
	    fileSha256: string;
	    presetId: string;
	    formatVersion: number;
	    appVersion: string;
	    actions: number;
	    eventRules: number;
	    audioToDownload: number;
	    audioReused: number;
	    mediaActionsDisabled: number;
	    missingMedia: string[];
	
	    static createFrom(source: any = {}) {
	        return new ImportPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.fileName = source["fileName"];
	        this.fileSha256 = source["fileSha256"];
	        this.presetId = source["presetId"];
	        this.formatVersion = source["formatVersion"];
	        this.appVersion = source["appVersion"];
	        this.actions = source["actions"];
	        this.eventRules = source["eventRules"];
	        this.audioToDownload = source["audioToDownload"];
	        this.audioReused = source["audioReused"];
	        this.mediaActionsDisabled = source["mediaActionsDisabled"];
	        this.missingMedia = source["missingMedia"];
	    }
	}
	export class ImportResult {
	    path: string;
	    formatVersion: number;
	    appVersion: string;
	    actions: number;
	    eventRules: number;
	    screens: number;
	    goals: number;
	    overlayWidgets: number;
	    eventListBox: boolean;
	    audioDownloaded: number;
	    audioReused: number;
	    mediaActionsDisabled: number;
	    backupPath: string;
	    configurationApplied: boolean;
	    runtimeReady: boolean;
	    runtimeWarning: string;
	
	    static createFrom(source: any = {}) {
	        return new ImportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.formatVersion = source["formatVersion"];
	        this.appVersion = source["appVersion"];
	        this.actions = source["actions"];
	        this.eventRules = source["eventRules"];
	        this.screens = source["screens"];
	        this.goals = source["goals"];
	        this.overlayWidgets = source["overlayWidgets"];
	        this.eventListBox = source["eventListBox"];
	        this.audioDownloaded = source["audioDownloaded"];
	        this.audioReused = source["audioReused"];
	        this.mediaActionsDisabled = source["mediaActionsDisabled"];
	        this.backupPath = source["backupPath"];
	        this.configurationApplied = source["configurationApplied"];
	        this.runtimeReady = source["runtimeReady"];
	        this.runtimeWarning = source["runtimeWarning"];
	    }
	}
	export class KeystrokeSafetyStatus {
	    stopped: boolean;
	    active: number;
	    maxPressesPerMinute: number;
	
	    static createFrom(source: any = {}) {
	        return new KeystrokeSafetyStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.stopped = source["stopped"];
	        this.active = source["active"];
	        this.maxPressesPerMinute = source["maxPressesPerMinute"];
	    }
	}
	export class OverlayScreen {
	    id: number;
	    queueLimit: number;
	    status: string;
	    queueDepth: number;
	    url: string;
	
	    static createFrom(source: any = {}) {
	        return new OverlayScreen(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.queueLimit = source["queueLimit"];
	        this.status = source["status"];
	        this.queueDepth = source["queueDepth"];
	        this.url = source["url"];
	    }
	}
	export class OverlayWidgetEntry {
	    id: string;
	    userId?: string;
	    username: string;
	    nickname: string;
	    avatarUrl: string;
	    text: string;
	    giftName: string;
	    giftCount: number;
	    giftCoins: number;
	    giftImageUrl: string;
	    value: number;
	    // Go type: time
	    receivedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new OverlayWidgetEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.userId = source["userId"];
	        this.username = source["username"];
	        this.nickname = source["nickname"];
	        this.avatarUrl = source["avatarUrl"];
	        this.text = source["text"];
	        this.giftName = source["giftName"];
	        this.giftCount = source["giftCount"];
	        this.giftCoins = source["giftCoins"];
	        this.giftImageUrl = source["giftImageUrl"];
	        this.value = source["value"];
	        this.receivedAt = this.convertValues(source["receivedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class OverlayWidgetSettings {
	    kind: string;
	    active: boolean;
	    textColor: string;
	    backgroundColor: string;
	    accentColor: string;
	    maxItems: number;
	    url: string;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new OverlayWidgetSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.active = source["active"];
	        this.textColor = source["textColor"];
	        this.backgroundColor = source["backgroundColor"];
	        this.accentColor = source["accentColor"];
	        this.maxItems = source["maxItems"];
	        this.url = source["url"];
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class OverlayWidgetState {
	    kind: string;
	    active: boolean;
	    entries: OverlayWidgetEntry[];
	
	    static createFrom(source: any = {}) {
	        return new OverlayWidgetState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.active = source["active"];
	        this.entries = this.convertValues(source["entries"], OverlayWidgetEntry);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SaweriaConnectionStatus {
	    configured: boolean;
	    connected: boolean;
	    state: string;
	    detail: string;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new SaweriaConnectionStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.configured = source["configured"];
	        this.connected = source["connected"];
	        this.state = source["state"];
	        this.detail = source["detail"];
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SetupSettings {
	    tiktokUsername: string;
	    autoConnectTikTokLive: boolean;
	    saweriaStreamKey: string;
	    saweriaStreamKeyConfigured: boolean;
	    clearSaweriaStreamKey: boolean;
	    obsAddress: string;
	    obsPort: number;
	    obsPassword: string;
	    obsPasswordConfigured: boolean;
	    clearObsPassword: boolean;
	    streamerbotAddress: string;
	    streamerbotPort: number;
	    streamerbotEndpoint: string;
	    streamerbotPassword: string;
	    streamerbotPasswordConfigured: boolean;
	    clearStreamerbotPassword: boolean;
	    minecraftPlayer: string;
	    minecraftAddress: string;
	    minecraftPort: number;
	    minecraftKey: string;
	    minecraftKeyConfigured: boolean;
	    clearMinecraftKey: boolean;
	    publicOverlayURL: string;
	    useLocalizedGiftNames: boolean;
	    useDisplayNames: boolean;
	    processFirstEmoteOnly: boolean;
	    queueKeystrokesByScreen: boolean;
	    tiktokLanguage: string;
	
	    static createFrom(source: any = {}) {
	        return new SetupSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tiktokUsername = source["tiktokUsername"];
	        this.autoConnectTikTokLive = source["autoConnectTikTokLive"];
	        this.saweriaStreamKey = source["saweriaStreamKey"];
	        this.saweriaStreamKeyConfigured = source["saweriaStreamKeyConfigured"];
	        this.clearSaweriaStreamKey = source["clearSaweriaStreamKey"];
	        this.obsAddress = source["obsAddress"];
	        this.obsPort = source["obsPort"];
	        this.obsPassword = source["obsPassword"];
	        this.obsPasswordConfigured = source["obsPasswordConfigured"];
	        this.clearObsPassword = source["clearObsPassword"];
	        this.streamerbotAddress = source["streamerbotAddress"];
	        this.streamerbotPort = source["streamerbotPort"];
	        this.streamerbotEndpoint = source["streamerbotEndpoint"];
	        this.streamerbotPassword = source["streamerbotPassword"];
	        this.streamerbotPasswordConfigured = source["streamerbotPasswordConfigured"];
	        this.clearStreamerbotPassword = source["clearStreamerbotPassword"];
	        this.minecraftPlayer = source["minecraftPlayer"];
	        this.minecraftAddress = source["minecraftAddress"];
	        this.minecraftPort = source["minecraftPort"];
	        this.minecraftKey = source["minecraftKey"];
	        this.minecraftKeyConfigured = source["minecraftKeyConfigured"];
	        this.clearMinecraftKey = source["clearMinecraftKey"];
	        this.publicOverlayURL = source["publicOverlayURL"];
	        this.useLocalizedGiftNames = source["useLocalizedGiftNames"];
	        this.useDisplayNames = source["useDisplayNames"];
	        this.processFirstEmoteOnly = source["processFirstEmoteOnly"];
	        this.queueKeystrokesByScreen = source["queueKeystrokesByScreen"];
	        this.tiktokLanguage = source["tiktokLanguage"];
	    }
	}
	export class ShopProduct {
	    id: number;
	    slug: string;
	    name: string;
	    description: string;
	    price: number;
	    badge: string;
	    deliveryMode: string;
	    inStock: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ShopProduct(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.slug = source["slug"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.price = source["price"];
	        this.badge = source["badge"];
	        this.deliveryMode = source["deliveryMode"];
	        this.inStock = source["inStock"];
	    }
	}
	export class ShopCatalog {
	    products: ShopProduct[];
	    botUsername: string;
	    paymentsReady: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ShopCatalog(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.products = this.convertValues(source["products"], ShopProduct);
	        this.botUsername = source["botUsername"];
	        this.paymentsReady = source["paymentsReady"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class SoundLibraryItem {
	    id: string;
	    name: string;
	    pageUrl: string;
	    audioUrl: string;
	
	    static createFrom(source: any = {}) {
	        return new SoundLibraryItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.pageUrl = source["pageUrl"];
	        this.audioUrl = source["audioUrl"];
	    }
	}
	export class TikTokCatalogItem {
	    id: string;
	    name: string;
	    coins: number;
	    imageUrl: string;
	
	    static createFrom(source: any = {}) {
	        return new TikTokCatalogItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.coins = source["coins"];
	        this.imageUrl = source["imageUrl"];
	    }
	}
	export class TikTokEventCatalog {
	    username: string;
	    roomId: string;
	    online: boolean;
	    gifts: TikTokCatalogItem[];
	    subscriberEmotes: TikTokCatalogItem[];
	    fanStickers: TikTokCatalogItem[];
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new TikTokEventCatalog(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.username = source["username"];
	        this.roomId = source["roomId"];
	        this.online = source["online"];
	        this.gifts = this.convertValues(source["gifts"], TikTokCatalogItem);
	        this.subscriberEmotes = this.convertValues(source["subscriberEmotes"], TikTokCatalogItem);
	        this.fanStickers = this.convertValues(source["fanStickers"], TikTokCatalogItem);
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TikTokProfile {
	    username: string;
	    nickname: string;
	    avatarUrl: string;
	
	    static createFrom(source: any = {}) {
	        return new TikTokProfile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.username = source["username"];
	        this.nickname = source["nickname"];
	        this.avatarUrl = source["avatarUrl"];
	    }
	}
	export class TikTokUsernameAccessResult {
	    username: string;
	    allowed: boolean;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new TikTokUsernameAccessResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.username = source["username"];
	        this.allowed = source["allowed"];
	        this.message = source["message"];
	    }
	}

}

export namespace main {
	
	export class PublicAuthState {
	    authenticated: boolean;
	    authorized: boolean;
	    email: string;
	    tiktokUsername: string;
	    message: string;
	    expired: boolean;
	    // Go type: time
	    expiresAt?: any;
	
	    static createFrom(source: any = {}) {
	        return new PublicAuthState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.authenticated = source["authenticated"];
	        this.authorized = source["authorized"];
	        this.email = source["email"];
	        this.tiktokUsername = source["tiktokUsername"];
	        this.message = source["message"];
	        this.expired = source["expired"];
	        this.expiresAt = this.convertValues(source["expiresAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PublicBackendStatus {
	    ready: boolean;
	    live: boolean;
	    actionsEnabled: boolean;
	    saweria: domain.SaweriaConnectionStatus;
	
	    static createFrom(source: any = {}) {
	        return new PublicBackendStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ready = source["ready"];
	        this.live = source["live"];
	        this.actionsEnabled = source["actionsEnabled"];
	        this.saweria = this.convertValues(source["saweria"], domain.SaweriaConnectionStatus);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace updater {
	
	export class Info {
	    available: boolean;
	    currentVersion: string;
	    latestVersion: string;
	    name: string;
	    notes: string;
	    publishedAt: string;
	    webUrl: string;
	    installerName: string;
	    downloaded: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Info(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.currentVersion = source["currentVersion"];
	        this.latestVersion = source["latestVersion"];
	        this.name = source["name"];
	        this.notes = source["notes"];
	        this.publishedAt = source["publishedAt"];
	        this.webUrl = source["webUrl"];
	        this.installerName = source["installerName"];
	        this.downloaded = source["downloaded"];
	    }
	}

}

