import { Component, inject, OnInit } from '@angular/core';
import { ExercisesService } from '../../services/exercises-service';
@Component({
  imports: [],
  selector: 'app-exercises',
  styleUrl: './exercises.scss',
  templateUrl: './exercises.html',
})
export class Exercises {
  service = inject(ExercisesService)
  ngOnInit(): void {
    this.service.getExercises().subscribe(e => console.log(e));
  }
}
