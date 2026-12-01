package course;

import java.sql.Connection;
import java.sql.DriverManager;
import java.sql.SQLException;
import org.springframework.stereotype.Component;

@Component
public class CourseDatabase {
    public Connection open() throws SQLException {
        String url = System.getenv().getOrDefault("COURSE_JDBC_URL", "jdbc:sqlite:course.db");
        String user = System.getenv("COURSE_DB_USER");
        String password = System.getenv("COURSE_DB_PASSWORD");
        return user == null ? DriverManager.getConnection(url) : DriverManager.getConnection(url, user, password);
    }
}
