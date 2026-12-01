package course;

import java.io.IOException;
import java.sql.Connection;
import java.sql.DriverManager;
import java.sql.SQLException;
import java.util.Map;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;

final class CourseSupport {
    private static final ObjectMapper JSON = new ObjectMapper();

    static JsonNode read(HttpServletRequest request) throws IOException {
        return JSON.readTree(request.getInputStream());
    }

    static void json(HttpServletResponse response, int status, Map<String, ?> data) throws IOException {
        response.setStatus(status);
        response.setContentType("application/json;charset=UTF-8");
        JSON.writeValue(response.getOutputStream(), data);
    }

    static Connection sqlite() throws SQLException {
        String url = System.getenv().getOrDefault("COURSE_JDBC_URL", "jdbc:sqlite:course.db");
        try {
            Class.forName("org.sqlite.JDBC");
        } catch (ClassNotFoundException e) {
            throw new SQLException("SQLite 驱动未加载", e);
        }
        return DriverManager.getConnection(url);
    }

    private CourseSupport() {}
}
