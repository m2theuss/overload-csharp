import { HttpClient } from '@angular/common/http';
import { inject, Service } from '@angular/core';
import { Observable } from 'rxjs';

export type Exercise = {
    id: number,
    name: string,
    muscle: string,
    type: string,
    authorId: number,
    isPublic: boolean
}
const url = "http://localhost:5071/api/exercises";
@Service()
export class ExercisesService {
    http = inject(HttpClient);
    getExercises():Observable<Exercise[]>{
        return this.http.get<Exercise[]>(url);
    }
}
