import { HttpClient, HttpRequest, httpResource } from "@angular/common/http";
import { inject, Injectable, Service, Signal } from "@angular/core";

@Service()
export class ConfigHomeService{
    getDefaultMessage(){
        return httpResource<{message: string}>(() => `http://localhost:5071/api/user`);
    }
}