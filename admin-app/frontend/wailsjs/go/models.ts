export namespace main {

	export class AdminConfigState {
	    projectUrl: string;
	    configured: boolean;

	    static createFrom(source: any = {}) {
	        return new AdminConfigState(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.projectUrl = source["projectUrl"];
	        this.configured = source["configured"];
	    }
	}
	export class AdminUser {
	    id: string;
	    email: string;
	    tiktokUsername: string;
	    active: boolean;
	    expired: boolean;
	    // Go type: time
	    expiresAt?: any;
	    emailConfirmed: boolean;
	    deviceBound: boolean;
	    // Go type: time
	    deviceBoundAt?: any;
	    // Go type: time
	    createdAt: any;
	    // Go type: time
	    lastSignInAt: any;

	    static createFrom(source: any = {}) {
	        return new AdminUser(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.email = source["email"];
	        this.tiktokUsername = source["tiktokUsername"];
	        this.active = source["active"];
	        this.expired = source["expired"];
	        this.expiresAt = this.convertValues(source["expiresAt"], null);
	        this.emailConfirmed = source["emailConfirmed"];
	        this.deviceBound = source["deviceBound"];
	        this.deviceBoundAt = this.convertValues(source["deviceBoundAt"], null);
	        this.createdAt = this.convertValues(source["createdAt"], null);
	        this.lastSignInAt = this.convertValues(source["lastSignInAt"], null);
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
	export class CreateAdminUserInput {
	    email: string;
	    password: string;
	    tiktokUsername: string;
	    trialDays: number;

	    static createFrom(source: any = {}) {
	        return new CreateAdminUserInput(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.email = source["email"];
	        this.password = source["password"];
	        this.tiktokUsername = source["tiktokUsername"];
	        this.trialDays = source["trialDays"];
	    }
	}
	export class UpdateAdminUserInput {
	    id: string;
	    email: string;
	    password: string;
	    tiktokUsername: string;
	    active: boolean;
	    trialDays: number;

	    static createFrom(source: any = {}) {
	        return new UpdateAdminUserInput(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.email = source["email"];
	        this.password = source["password"];
	        this.tiktokUsername = source["tiktokUsername"];
	        this.active = source["active"];
	        this.trialDays = source["trialDays"];
	    }
	}

}
